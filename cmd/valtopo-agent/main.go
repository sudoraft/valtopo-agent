// valtopo-agent is Valtopo's open-source monitoring agent. It collects resource usage, system information and
// installed packages and sends them to Valtopo over outbound HTTPS only. The server cannot send it commands.
//
// Commands: install, run, connect, disconnect, pause, resume, check, preview, status, config, admin reset-password,
// uninstall, version. The connection to Valtopo is optional: without it the agent runs standalone. Output is localized
// (en, tr, de, fr, es) from --lang, VALTOPO_LANG or the system locale; logs stay in English.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/auth"
	"github.com/sudoraft/valtopo-agent/internal/buildinfo"
	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/config"
	"github.com/sudoraft/valtopo-agent/internal/engine"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/localui"
	"github.com/sudoraft/valtopo-agent/internal/logbuf"
	"github.com/sudoraft/valtopo-agent/internal/paths"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/service"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// lang is the output language of this invocation.
var lang = i18n.Detect()

// t translates a catalog key into the output language.
func t(key string, pairs ...string) string { return i18n.T(lang, key, pairs...) }

// main picks and runs the sub-command.
func main() {
	args := os.Args[1:]
	// A leading --lang applies to every command: valtopo-agent --lang tr status
	if len(args) > 0 && (args[0] == "--lang" || strings.HasPrefix(args[0], "--lang=")) {
		value := strings.TrimPrefix(args[0], "--lang=")
		if args[0] == "--lang" && len(args) > 1 {
			value, args = args[1], args[1:]
		}
		args = args[1:]
		if code := i18n.Normalize(value); code != "" {
			lang = code
		} else {
			fmt.Fprintln(os.Stderr, "✖", t("cli.unknownLanguage", "lang", value))
			os.Exit(2)
		}
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, t("cli.usage", "version", buildinfo.Version))
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch args[0] {
	case "install":
		err = install(ctx, args[1:])
	case "run":
		err = run(args[1:])
	case "connect":
		err = connect(ctx, args[1:])
	case "disconnect":
		err = disconnect(ctx)
	case "pause", "resume":
		err = pause(ctx, args[0] == "pause")
	case "check":
		err = check(ctx)
	case "preview":
		err = preview(ctx)
	case "status":
		err = status(ctx)
	case "config":
		err = showConfig()
	case "admin":
		if len(args) < 2 || args[1] != "reset-password" {
			err = errors.New(t("admin.usage"))
		} else {
			err = resetPassword(ctx)
		}
	case "uninstall":
		err = uninstall(args[1:])
	case "version", "--version", "-v":
		fmt.Println(t("cli.version", "version", buildinfo.Version, "commit", or(buildinfo.Commit, "dev"),
			"platform", runtime.GOOS+"/"+runtime.GOARCH, "go", runtime.Version(), "server", buildinfo.ServerURL))
	case "help", "--help", "-h":
		fmt.Println(t("cli.usage", "version", buildinfo.Version))
	default:
		fmt.Fprintln(os.Stderr, t("cli.usage", "version", buildinfo.Version))
		os.Exit(2)
	}
	// --help on a command already printed that command's flags: it is not a failure.
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "✖", i18n.Localize(lang, err))
		os.Exit(1)
	}
}

// ── install ─────────────────────────────────────────────────────────────────

// install generates the administrator password and installs and starts the service; with a token (Token ID and
// Token Secret) it also connects to Valtopo, without one the agent runs standalone. It needs administrator rights.
// The password is printed exactly once; only its argon2id hash is stored.
//
// Running it again on an existing installation is an upgrade (the install scripts do this): the administrator
// password and the settings are kept, an active enrollment is kept (a token is then ignored with a note, unless
// --force asks to enroll again), a revoked one is replaced when a token is given, and the service is reinstalled
// and restarted so it runs the new binary.
func install(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	token := tokenFlags(flags)
	account := flags.String("user", service.DefaultUser(), "account the service runs as")
	noService := flags.Bool("no-service", false, "enroll only, do not install the service")
	force := flags.Bool("force", false, "enroll again if already enrolled")
	if err := token.parse(flags, args); err != nil {
		return err
	}
	if err := token.check(); err != nil {
		return err
	}
	if !paths.IsAdmin() {
		return i18n.New("install.needAdmin")
	}
	server, err := buildinfo.Server()
	if err != nil {
		return err
	}
	// On Windows the data directory inherits a ProgramData ACL that every user can read: it is locked down before
	// the database (and the private key in it) is written.
	if runtime.GOOS == "windows" {
		if err := paths.SecureDataDir(""); err != nil {
			return err
		}
	}
	st, err := store.Open(paths.Database())
	if err != nil {
		return err
	}
	defer st.Close()
	existing, identityErr := st.Identity(ctx)
	enrolled := identityErr == nil && !existing.Revoked
	_, adminErr := st.Admin(ctx)
	if adminErr != nil && !errors.Is(adminErr, store.ErrNotFound) {
		return adminErr
	}
	upgrade := adminErr == nil
	if token.given() && enrolled && !*force {
		step(t("install.keepEnrollment", "agentId", clean(existing.AgentID)))
	} else if token.given() {
		step(t("install.enrolling", "server", server))
		if _, err = engine.Enroll(ctx, st, server, *token.id, *token.secret); err != nil {
			return i18n.New("install.enrollFailed", "detail", i18n.Localize(lang, err))
		}
	}
	if _, err := engine.New(ctx, st, server, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		return err
	}
	// The commented default config.yaml is written once and never overwritten, so a reinstall keeps the settings.
	// It is checked before the password is replaced: a broken file must not cost the administrator the old one.
	if _, err := config.WriteDefault(paths.Config()); err != nil {
		return err
	}
	cfg, err := config.Load(paths.Config())
	if err != nil {
		return err
	}
	// An upgrade keeps the administrator password; only a new installation (or a lost record) gets one.
	password := ""
	if !upgrade {
		step(t("install.password"))
		if password, err = newAdminPassword(ctx, st); err != nil {
			return err
		}
	}
	summary := engine.ReadStatus(ctx, st)
	detail, action := "standalone", "installed"
	if summary.Enrolled && !summary.Revoked {
		detail = summary.AgentID
	}
	if upgrade {
		action = "upgraded"
	}
	_ = st.Audit(ctx, "install", action, detail)
	if !*noService {
		// CLI commands run as root hand the data directory back to this account (see closeStore).
		if err := st.SetSetting(ctx, serviceAccountKey, *account); err != nil {
			return err
		}
	}
	st.Close()

	// From here on the new password is already stored, so it is printed even when a service step fails.
	printPassword := func() {
		if password != "" {
			fmt.Printf("\n  admin / %s: %s   %s\n", t("install.passwordLabel"), password, t("install.passwordOnce"))
		}
	}
	if !*noService {
		step(t("install.service", "name", service.Name()))
		svc, err := service.Reinstall(*account)
		if err != nil {
			printPassword()
			return i18n.New("install.serviceFailed", "detail", err.Error())
		}
		if err := paths.SecureDataDir(*account); err != nil {
			printPassword()
			return err
		}
		if err := svc.Start(); err != nil {
			printPassword()
			return i18n.New("install.startFailed", "detail", err.Error())
		}
	} else if err := paths.SecureDataDir(""); err != nil && runtime.GOOS == "windows" {
		printPassword()
		return err
	}

	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 1, ' ', 0)
	connected := summary.Enrolled && !summary.Revoked
	if connected {
		fmt.Printf("\n✔ %s\n", t("install.done", "environment", clean(or(summary.EnvironmentName, summary.EnvironmentID))))
		fmt.Fprintf(writer, "  %s\t: %s\n", t("install.agentId"), clean(summary.AgentID))
	} else {
		fmt.Printf("\n✔ %s\n", t("install.standalone"))
		fmt.Fprintf(writer, "  %s\t: %s\n", t("install.modeLabel"), t("status.modeStandalone"))
	}
	fmt.Fprintf(writer, "  %s\t: %s\n", t("install.localUI"), uiURL(cfg.UI))
	fmt.Fprintf(writer, "  %s\t: %s\n", t("status.config"), paths.Config())
	fmt.Fprintf(writer, "  %s\t: admin\n", t("install.user"))
	if password != "" {
		fmt.Fprintf(writer, "  %s\t: %s   %s\n", t("install.passwordLabel"), password, t("install.passwordOnce"))
	} else {
		fmt.Fprintf(writer, "  %s\t: %s\n", t("install.passwordLabel"), t("install.passwordUnchanged"))
	}
	if connected {
		fmt.Fprintf(writer, "  %s\t: %s\n", t("install.panelLabel"), t("install.panel"))
	}
	return writer.Flush()
}

// newAdminPassword generates a new administrator password, stores its hash and returns the plain password.
func newAdminPassword(ctx context.Context, st *store.Store) (string, error) {
	password, err := auth.GeneratePassword()
	if err != nil {
		return "", err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", err
	}
	return password, st.SetAdminPassword(ctx, "admin", hash)
}

// ── run ─────────────────────────────────────────────────────────────────────

// run runs the agent: the collection/delivery loop and the local UI. The service manager or Docker calls it.
// In Docker there is no install script: without an enrollment the agent enrolls with VALTOPO_TOKEN_ID and
// VALTOPO_TOKEN_SECRET and prints the administrator password once. The UI address can be given as flags
// (--ui-host, --ui-port, --ui-allowed-ips) or VALTOPO_UI_* variables instead of config.yaml.
func run(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	ui := uiFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	// A broken config.yaml (or UI flag) stops the agent with a clear message instead of silently exposing (or hiding)
	// the UI. The service manager restarts it, and "valtopo-agent config" shows what is wrong.
	_, _ = config.WriteDefault(paths.Config())
	cfg, err := loadConfig(ui)
	if err != nil {
		return err
	}
	logs := logbuf.New(1000, os.Stderr)
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: logLevel(cfg.Log.Level)}))
	return service.Run(service.DefaultUser(), func(ctx context.Context) error {
		server, err := buildinfo.Server()
		if err != nil {
			return err
		}
		st, err := store.Open(paths.Database())
		if err != nil {
			log.Error("could not open the database", "path", paths.Database(), "error", err)
			return err
		}
		defer st.Close()
		if _, err := st.Identity(ctx); errors.Is(err, store.ErrNotFound) {
			tokenID, tokenSecret := os.Getenv("VALTOPO_TOKEN_ID"), os.Getenv("VALTOPO_TOKEN_SECRET")
			if tokenID != "" || tokenSecret != "" {
				enrollment, err := engine.Enroll(ctx, st, server, tokenID, tokenSecret)
				if err != nil {
					log.Error("enrollment failed", "error", err)
				} else {
					log.Info("agent enrolled", "agentId", enrollment.Identity.AgentID, "environment", enrollment.EnvironmentName)
				}
			} else {
				log.Warn("agent is not enrolled; enroll from Maintenance in the local UI or with 'valtopo-agent install'")
			}
		}
		if _, err := st.Admin(ctx); errors.Is(err, store.ErrNotFound) {
			password, err := newAdminPassword(ctx, st)
			if err != nil {
				return err
			}
			// Printed only on the very first run without an install script (Docker, for example).
			fmt.Fprintf(os.Stderr, "\n%s\n\n", t("run.adminPassword", "password", password))
		}
		eng, err := engine.New(ctx, st, server, log)
		if err != nil {
			return err
		}
		ui, err := localui.New(st, eng, server, logs, log)
		if err != nil {
			return err
		}
		eng.Thresholds = engine.Thresholds{CPU: cfg.Monitoring.CPUPct, Memory: cfg.Monitoring.MemoryPct, Disk: cfg.Monitoring.DiskPct}
		ui.Config, ui.ConfigPath = cfg.UI, paths.Config()
		log.Info("agent started", "version", buildinfo.Version, "server", server, "config", paths.Config())
		eng.Emit(ctx, engine.SeverityInfo, "agent.started", "", i18n.New("event.agentStarted", "version", buildinfo.Version))
		if cfg.UI.Enabled {
			go func() {
				if err := ui.ListenAndServe(ctx); err != nil {
					log.Error("could not start the local UI", "error", err)
				}
			}()
		} else {
			log.Info("local UI is disabled in the config file", "config", paths.Config())
		}
		eng.Run(ctx)
		log.Info("agent stopped")
		return nil
	})
}

// ── connection ──────────────────────────────────────────────────────────────

// connect enrolls with Valtopo using an enrollment token (Token ID and Token Secret). A running service picks the
// new identity up by itself.
func connect(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("connect", flag.ContinueOnError)
	token := tokenFlags(flags)
	if err := token.parse(flags, args); err != nil {
		return err
	}
	if !token.given() {
		return i18n.New("connect.needToken")
	}
	if err := token.check(); err != nil {
		return err
	}
	server, err := buildinfo.Server()
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	if identity, err := st.Identity(ctx); err == nil && !identity.Revoked {
		return i18n.New("connect.already")
	}
	step(t("install.enrolling", "server", server))
	enrollment, err := engine.Enroll(ctx, st, server, *token.id, *token.secret)
	if err != nil {
		return i18n.New("install.enrollFailed", "detail", i18n.Localize(lang, err))
	}
	_ = st.Audit(ctx, "cli", "connected", enrollment.Identity.AgentID+" · "+enrollment.EnvironmentName)
	fmt.Println("✔", t("connect.done", "environment", or(enrollment.EnvironmentName, enrollment.Identity.EnvironmentID), "agentId", enrollment.Identity.AgentID))
	return nil
}

// disconnect tells the server this machine leaves Valtopo and deletes the local identity; the agent keeps running
// standalone.
func disconnect(ctx context.Context) error {
	server, err := buildinfo.Server()
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	if _, err := st.Identity(ctx); err != nil {
		return i18n.New("disconnect.notConnected")
	}
	step(t("disconnect.working"))
	notified, err := engine.Disconnect(ctx, st, server, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return err
	}
	_ = st.Audit(ctx, "cli", "disconnected", "")
	if notified {
		fmt.Println("✔", t("disconnect.done"))
	} else {
		fmt.Println("!", t("disconnect.localOnly"))
	}
	return nil
}

// pause pauses (or resumes) sending to Valtopo.
func pause(ctx context.Context, paused bool) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	if _, err := st.Identity(ctx); err != nil {
		return i18n.New("disconnect.notConnected")
	}
	if err := engine.SetPaused(ctx, st, paused); err != nil {
		return err
	}
	action, message := "resumed", "resume.done"
	if paused {
		action, message = "paused", "pause.done"
	}
	_ = st.Audit(ctx, "cli", action, "")
	fmt.Println("✔", t(message))
	return nil
}

// openStore opens the database for a CLI command, with a permission hint when that fails.
func openStore() (*store.Store, error) {
	st, err := store.Open(paths.Database())
	if err != nil {
		return nil, adminHint(err)
	}
	return st, nil
}

// serviceAccountKey is the setting that remembers the account "install --user" set the service up with.
const serviceAccountKey = "service.account"

// closeStore closes the database. When the command ran as root, the files it may have created (SQLite's -wal and
// -shm) are handed back to the account the service runs as, so the service can still write them afterwards.
func closeStore(st *store.Store) {
	account := st.Setting(context.Background(), serviceAccountKey, service.DefaultUser())
	st.Close()
	if paths.IsAdmin() {
		_ = paths.SecureDataDir(account)
	}
}

// ── check / preview / status ────────────────────────────────────────────────

// check runs every collector without sending anything and prints its state and, when access is denied, how to
// grant it.
func check(ctx context.Context) error {
	configs := map[string]store.CollectorConfig{}
	env := &collector.Env{}
	// openStore/closeStore, so -wal and -shm files a root run creates are handed back to the service account.
	if st, err := openStore(); err == nil {
		configs, _ = st.Collectors(ctx)
		env.Filters = engine.LoadFilters(ctx, st)
		closeStore(st)
	} else {
		fmt.Fprintln(os.Stderr, "!", t("check.dbFallback", "detail", i18n.Localize(lang, err)))
	}
	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", t("check.collector"), t("check.enabled"), t("check.state"), t("check.reason"))
	hints := []string{}
	for _, c := range collector.All() {
		enabled := c.DefaultEnabled()
		if config, ok := configs[c.ID()]; ok {
			enabled = config.Enabled
		}
		result := &collector.Result{Sample: &protocol.Sample{}}
		collectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		state, reason := collector.StateOf(c.Collect(collectCtx, env, result))
		cancel()
		detail := ""
		if reason != nil {
			detail = reason.In(lang)
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", c.ID(), yesNo(enabled), t("state."+state), detail)
		if state == collector.StateDenied && c.Hint() != "" {
			hints = append(hints, fmt.Sprintf("  %s: %s", c.ID(), c.Hint()))
		}
	}
	writer.Flush()
	if len(hints) > 0 {
		fmt.Println("\n" + t("check.howTo"))
		fmt.Println(strings.Join(hints, "\n"))
	}
	fmt.Println("\n" + t("check.nothingSent"))
	return nil
}

// preview prints the JSON of the next report and inventory; with an empty queue it also shows a sample collected now.
func preview(ctx context.Context) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	server, _ := buildinfo.Server()
	eng, err := engine.New(ctx, st, server, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return err
	}
	if count, _, _ := st.OutboxStats(ctx); count == 0 {
		time.Sleep(time.Second)
		if sample := eng.CollectSample(ctx, true); sample != nil {
			fmt.Println("# " + t("preview.liveSample"))
			data, _ := json.MarshalIndent(sample, "", "  ")
			fmt.Println(string(data))
		}
	}
	report, inventory := localui.Preview(ctx, eng)
	fmt.Println("# " + t("preview.report", "path", protocol.PathReport))
	fmt.Println(report)
	if inventory != "" {
		fmt.Println("\n# " + t("preview.inventory", "path", protocol.PathInventory))
		fmt.Println(inventory)
	}
	return nil
}

// status prints the enrollment, connection and queue status.
func status(ctx context.Context) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	s := engine.ReadStatus(ctx, st)
	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	row := func(label, value string) { fmt.Fprintf(writer, "%s\t%s\n", label, clean(value)) }
	row(t("status.version"), buildinfo.Version)
	mode := t("status.modeStandalone")
	if s.Enrolled && s.Paused {
		mode = t("status.modePaused")
	} else if s.Enrolled {
		mode = t("status.modeConnected")
	}
	row(t("status.mode"), mode)
	if s.Revoked {
		row(t("status.state"), t("status.revoked"))
	}
	row(t("status.agentId"), or(s.AgentID, "—"))
	row(t("status.environment"), or(strings.TrimSpace(s.EnvironmentName+" "+s.EnvironmentID), "—"))
	row(t("status.server"), or(s.Server, buildinfo.ServerURL))
	row(t("status.lastSuccess"), formatTime(s.LastSuccessAt))
	lastError := "—"
	if s.LastError != nil {
		lastError = s.LastError.In(lang) + "  " + formatTime(s.LastErrorAt)
	}
	row(t("status.lastError"), lastError)
	row(t("status.queue"), t("status.queueValue", "count", strconv.Itoa(s.QueueCount), "bytes", humanBytes(s.QueueBytes)))
	row(t("status.pendingInventory"), yesNo(s.PendingInv))
	if cfg, err := loadConfig(nil); err == nil {
		row(t("status.localUI"), uiURL(cfg.UI))
	}
	row(t("status.config"), paths.Config())
	if svc, err := service.Handle(service.DefaultUser()); err == nil {
		if state, err := svc.Status(); err == nil {
			label := t("status.serviceStopped")
			if state == 1 {
				label = t("status.serviceRunning")
			}
			row(t("status.service"), label)
		} else {
			row(t("status.service"), t("status.serviceMissing"))
		}
	}
	return writer.Flush()
}

// ── config ──────────────────────────────────────────────────────────────────

// showConfig checks config.yaml and prints the settings in effect. It needs no administrator rights when the file is
// readable, and fails (exit code 1) when the file is invalid, so it can run before restarting the service.
func showConfig() error {
	path := paths.Config()
	cfg, err := loadConfig(nil)
	if err != nil {
		return err
	}
	file := path
	if _, statErr := os.Stat(path); statErr != nil {
		file += "  (" + t("config.defaults") + ")"
	}
	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	row := func(label, value string) { fmt.Fprintf(writer, "%s\t%s\n", label, value) }
	row(t("status.config"), file)
	if cfg.UI.Enabled {
		row(t("status.localUI"), uiURL(cfg.UI))
	} else {
		row(t("status.localUI"), t("config.disabled"))
	}
	row(t("config.listen"), cfg.UI.Address())
	allowed := t("config.allowedNone")
	if len(cfg.UI.AllowedIPs) > 0 {
		allowed = strings.Join(cfg.UI.AllowedIPs, ", ")
	}
	row(t("config.allowed"), allowed)
	if !cfg.UI.Local() || cfg.UI.TLS.CertFile != "" {
		certificate := t("config.selfSigned")
		if cfg.UI.TLS.CertFile != "" {
			certificate = cfg.UI.TLS.CertFile
		}
		row(t("config.certificate"), certificate)
	}
	row(t("config.session"), t("config.sessionValue", "idle", shortDuration(cfg.UI.SessionIdle), "lifetime", shortDuration(cfg.UI.SessionLifetime)))
	percent := func(value float64) string {
		if value == 0 {
			return t("config.off")
		}
		return strconv.FormatFloat(value, 'f', -1, 64) + "%"
	}
	row(t("config.thresholds"), t("config.thresholdsValue", "cpu", percent(cfg.Monitoring.CPUPct), "memory", percent(cfg.Monitoring.MemoryPct), "disk", percent(cfg.Monitoring.DiskPct)))
	row(t("config.logLevel"), cfg.Log.Level)
	if err := writer.Flush(); err != nil {
		return err
	}
	fmt.Println("\n✔", t("config.valid"))
	return nil
}

// uiURL is the address to open the local UI at. For 0.0.0.0 / :: it uses the machine's host name.
func uiURL(ui config.UI) string {
	scheme := "http"
	if !ui.Local() || ui.TLS.CertFile != "" {
		scheme = "https"
	}
	host := ui.Host
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		if name, err := os.Hostname(); err == nil && name != "" {
			host = name
		}
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(ui.Port))
}

// shortDuration prints 30m instead of 30m0s and 12h instead of 12h0m0s.
func shortDuration(value time.Duration) string {
	text := value.String()
	if strings.HasSuffix(text, "m0s") {
		text = strings.TrimSuffix(text, "0s")
	}
	if strings.HasSuffix(text, "h0m") {
		text = strings.TrimSuffix(text, "0m")
	}
	return text
}

// logLevel turns the config's log level into slog's.
func logLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// ── admin / uninstall ───────────────────────────────────────────────────────

// resetPassword generates a new administrator password; it requires administrator rights on the machine.
// The running service ends the local UI sessions signed in before the reset within a second (it compares the
// sessions with the password's change time).
func resetPassword(ctx context.Context) error {
	if !paths.IsAdmin() {
		return i18n.New("admin.needAdmin")
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer closeStore(st)
	password, err := newAdminPassword(ctx, st)
	if err != nil {
		return err
	}
	_ = st.Audit(ctx, "cli", "passwordReset", "")
	fmt.Printf("✔ %s   %s\n", t("admin.newPassword", "password", password), t("install.passwordOnce"))
	return nil
}

// uninstall stops and removes the service; --purge also deletes the database (identity, queue, settings).
func uninstall(args []string) error {
	flags := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	purge := flags.Bool("purge", false, "also delete the database")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !paths.IsAdmin() {
		return i18n.New("uninstall.needAdmin")
	}
	svc, err := service.Handle(service.DefaultUser())
	if err != nil {
		return err
	}
	if _, err := svc.Status(); err == nil {
		_ = svc.Stop()
		if err := svc.Uninstall(); err != nil {
			return err
		}
		step(t("uninstall.serviceRemoved"))
	}
	if *purge {
		if err := os.RemoveAll(paths.DataDir()); err != nil {
			return err
		}
		step(t("uninstall.purged", "path", paths.DataDir()))
	}
	fmt.Println(t("uninstall.note"))
	return nil
}

// ── helpers ─────────────────────────────────────────────────────────────────

// tokenParts holds the two parts of an enrollment token from --token-id/--token-secret, falling back to
// VALTOPO_TOKEN_ID/VALTOPO_TOKEN_SECRET. The environment is the safer way to pass them: command-line arguments show
// up in the process list.
type tokenParts struct {
	id, secret *string
}

// uiParts are the local UI address settings given to "run" itself rather than in config.yaml. Docker users set them
// with "-e VALTOPO_UI_HOST=…" or as flags after the image name ("… valtopo-agent:latest run --ui-port 3001").
type uiParts struct{ host, port, allowedIPs string }

// uiSource names the flags and environment variables in error messages.
const uiSource = "--ui-host/--ui-port/--ui-allowed-ips, VALTOPO_UI_HOST/VALTOPO_UI_PORT/VALTOPO_UI_ALLOWED_IPS"

// uiFlags registers the UI flags of "run"; the returned value is filled when the flags are parsed.
func uiFlags(flags *flag.FlagSet) *uiParts {
	ui := &uiParts{}
	flags.StringVar(&ui.host, "ui-host", "", "local UI address: 127.0.0.1, 0.0.0.0, :: or an address of this machine (VALTOPO_UI_HOST)")
	flags.StringVar(&ui.port, "ui-port", "", "local UI port (VALTOPO_UI_PORT)")
	flags.StringVar(&ui.allowedIPs, "ui-allowed-ips", "", "comma-separated IPs or CIDR ranges allowed to open the UI from other machines (VALTOPO_UI_ALLOWED_IPS)")
	return ui
}

// loadConfig reads config.yaml and puts the UI settings on top: flags first, then the environment, then the file.
// VALTOPO_UI_LISTEN (host:port, used by "make run") is read as well; VALTOPO_UI_HOST and VALTOPO_UI_PORT win over its
// two halves.
// "status" and "config" pass no flags but still see the environment, so "docker exec … valtopo-agent config" shows
// the address the container's "run" listens on.
func loadConfig(ui *uiParts) (*config.Config, error) {
	cfg, err := config.Load(paths.Config())
	if err != nil {
		return nil, err
	}
	if ui == nil {
		ui = &uiParts{}
	}
	host, port := os.Getenv("VALTOPO_UI_HOST"), os.Getenv("VALTOPO_UI_PORT")
	if listen := os.Getenv("VALTOPO_UI_LISTEN"); listen != "" {
		listenHost, listenPort, err := net.SplitHostPort(listen)
		if err != nil {
			return nil, fmt.Errorf("VALTOPO_UI_LISTEN %q: %w", listen, err)
		}
		host, port = or(host, listenHost), or(port, listenPort)
	}
	host, port = or(ui.host, host), or(ui.port, port)
	allowed := or(ui.allowedIPs, os.Getenv("VALTOPO_UI_ALLOWED_IPS"))
	if host == "" && port == "" && allowed == "" {
		return cfg, nil
	}
	return cfg, cfg.Override(host, port, allowed, uiSource)
}

// tokenFlags registers --token-id and --token-secret on a command. The environment is not their default value:
// the flag package prints defaults in its usage text, so a mistyped flag would print the Token Secret.
func tokenFlags(flags *flag.FlagSet) tokenParts {
	return tokenParts{
		id:     flags.String("token-id", "", "enrollment Token ID (vt_id_…), or VALTOPO_TOKEN_ID"),
		secret: flags.String("token-secret", "", "enrollment Token Secret (vt_sec_…), or VALTOPO_TOKEN_SECRET"),
	}
}

// parse parses the command's arguments and then takes the parts that were not given as flags from the environment.
func (k tokenParts) parse(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *k.id == "" {
		*k.id = os.Getenv("VALTOPO_TOKEN_ID")
	}
	if *k.secret == "" {
		*k.secret = os.Getenv("VALTOPO_TOKEN_SECRET")
	}
	return nil
}

// given reports whether at least one part was given.
func (k tokenParts) given() bool {
	return strings.TrimSpace(*k.id) != "" || strings.TrimSpace(*k.secret) != ""
}

// check fails when only one part was given or a part is malformed; giving neither is fine (standalone install).
func (k tokenParts) check() error {
	if !k.given() {
		return nil
	}
	_, _, err := engine.CheckToken(*k.id, *k.secret)
	return err
}

// clean makes text read from the database safe to print. The service account can write the database, and these
// commands print it in an administrator's terminal: control characters and escape sequences are dropped.
func clean(value string) string { return transport.CleanText(value, 500) }

// step prints an installation step.
func step(message string) { fmt.Println("→", message) }

// adminHint adds a permission hint when the database cannot be opened by a non-administrator.
func adminHint(err error) error {
	if !paths.IsAdmin() {
		return i18n.New("error.adminHint", "detail", err.Error())
	}
	return err
}

// formatTime prints a time in local time, or "—" when it is zero.
func formatTime(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return value.Local().Format("2006-01-02 15:04:05")
}

// yesNo turns a boolean into text.
func yesNo(value bool) string {
	if value {
		return t("common.yes")
	}
	return t("common.no")
}

// or returns fallback when value is empty.
func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// humanBytes formats a byte count.
func humanBytes(value int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	size := float64(value)
	unit := 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	return strconv.FormatFloat(size, 'f', 1, 64) + " " + units[unit]
}
