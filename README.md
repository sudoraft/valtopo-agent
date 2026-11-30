<p align="center">
  <img src="ui/public/favicon.svg" alt="Valtopo" width="96" height="96">
</p>

# Valtopo Agent

**English** · [Türkçe](README.tr.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md)

The **open-source** monitoring agent of [Valtopo](https://valtopo.com), a [Sudoraft](https://sudoraft.com) product. It collects resource usage (CPU, memory,
disk, network), system information, services, containers and installed packages, and sends them to Valtopo over
**outbound HTTPS only**. A single static Go binary for Linux, Windows and macOS. MIT licensed.

The agent ships with a local web UI in the same design language as the Valtopo panel: an overview with trends and
**containers** (state, health, CPU, memory, traffic, ports and the networks that connect them), a 2D **connection
map** (who connects to the machine, on which port, which program answers and where it connects to), an **event
log**, an **inventory** of everything on it, and the settings that decide what is collected. The UI, the
command line and the install scripts speak five languages: English, Türkçe, Deutsch, Français and Español.

**The connection to Valtopo is optional.** Installed without a token, the agent runs standalone: it collects, shows
everything locally and sends nothing. Connect, pause or disconnect at any time from the UI or the command line.

<p align="center"><img src="docs/screenshots/overview-en.jpg" alt="The agent's local web UI: overview" width="900"></p>

## Principles

1. **Outbound only.** No port is exposed to the network; Valtopo cannot connect to the agent.
2. **No remote execution.** The protocol has no commands, scripts or file requests. Even a compromised server
   cannot reach machines through their agents.
3. **No permission, no crash.** Data the operating system does not allow is not collected; the agent reports
   "permission denied" and shows how to grant it.
4. **Sensitive data stays off.** Process arguments, environment variables and file contents are never read.
5. **Everyone can inspect it.** The *Preview* page shows the exact JSON of the next delivery.
6. **Local stays local.** The connection map and the event log live on the machine only; neither is part of the
   protocol.

## Install

To connect it to Valtopo, create an enrollment token in the panel under **Monitoring → Agents → Install agent**.
A token has two parts: a **Token ID** (`vt_id_…`, always visible in the panel) and a **Token Secret** (`vt_sec_…`,
shown only once). When you create it you also list the **IP addresses allowed** to use it (single addresses or CIDR
ranges, e.g. `203.0.113.10`, `10.0.0.0/24`; `0.0.0.0/0` / `::/0` allow every address). The server checks the
machine's address — the public one, if it is behind NAT — when the agent enrolls and on every request after that;
the list can be edited in the panel at any time. Leave the token out to install the agent standalone.

```sh
# Linux / macOS — connected: the script asks for the Token Secret (input hidden)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX

# Linux / macOS — unattended: VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET come from your secret store
curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh

# Linux / macOS — standalone (nothing is sent; connect later if you want)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh
```

```powershell
# Windows (elevated PowerShell) — asks for the Token Secret; unattended: set $env:VALTOPO_TOKEN_SECRET first
& ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX
```

```sh
# Docker — runs as UID 10001; "-e NAME" passes the exported variables without putting the secret on the command line
docker run -d --name valtopo-agent --restart unless-stopped \
  --pid host --network host \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
  -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
  ghcr.io/sudoraft/valtopo-agent:latest
```

Keep the Token Secret off the command line: an argument shows up in `ps`, the shell history and sudo's log.
`--token-secret` / `-TokenSecret` still work as a fallback (the scripts warn when they are used). Running a script
again upgrades the agent and keeps its enrollment, administrator password and settings.

The Docker image mounts the host root read-only because the disk collector measures every host filesystem under
`/host`; as an unprivileged user the agent can read only what any unprivileged host user can. Containers, process
names of other users' sockets and SMART need extra rights in Docker; the trade-offs (and the one-time `chown` when
upgrading from an image that ran as root) are listed in [packaging/Dockerfile](packaging/Dockerfile).

Docker is for **Linux hosts**. On macOS and Windows, Docker Desktop runs containers in a Linux VM: the agent would
monitor that VM, and its UI would listen on the VM's 127.0.0.1, out of reach — use the install script there. With
`--network host` Docker maps no ports (`docker ps` shows none); the UI listens on the host's `127.0.0.1:7878`. To
open it from another machine, add the UI settings to `docker run` (they win over `config.yaml`):

```sh
  -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
```

Any address other than loopback serves HTTPS only (self-signed unless you set a certificate), and only to the allowed
addresses. Flags work too, after the image name: `… valtopo-agent:latest run --ui-host 10.0.0.5 --ui-port 3001`.

The install scripts ([packaging/install.sh](packaging/install.sh), [packaging/install.ps1](packaging/install.ps1))
verify the archive's SHA-256 checksum and **cosign signature** and stop if either fails. cosign is not a prerequisite: without it the
script downloads a pinned cosign release (checked against its SHA-256), uses it for the check and deletes it. They create an
unprivileged system user, install and start the service (and connect it when a token is given), then print the local
UI password **once**. With Docker, `VALTOPO_TOKEN_ID` / `VALTOPO_TOKEN_SECRET` are optional too. The token is used
only to enroll; the agent never stores it (it creates its own key instead).

If the server answers that the machine's IP address is not allowed, the agent shows that address in the local UI and
in `valtopo-agent status`. Add it to the token's allowed IP list in the panel: the agent keeps its queue, retries
every 5 minutes and continues by itself.

## Local web UI

Served on `http://127.0.0.1:7878` by default (this machine only). Sign in as `admin` with the password printed at installation.
Pages refresh themselves; the interval (off, 5 s, 15 s, 30 s, 1 min) is chosen per browser.

| Page | What it shows |
|---|---|
| Overview | CPU, memory, fullest disk and network with two-hour trends; machine details; the optional Valtopo connection; what needs attention; containers with state, health checks, CPU (one-hour trend), memory, network and disk I/O, ports, compose project, and the Docker networks that link them |
| Topology | Two views. **Connection map**: a 2D map that fits the page — inbound clients on the left, the programs and containers on the machine with their listening ports (exposed or local only) in the middle, outbound destinations on the right, plus calls between programs on the machine; select an item to see who uses it. **Layers**: network interfaces, workloads, storage and software, like the panel's map |
| Events | What changed: containers created, started, stopped or unhealthy; services failing and recovering; new or closed listening ports; CPU, memory and disk above the thresholds; failing SMART. Kept for 30 days |
| Inventory | Everything on the machine as a hierarchy or a flat list, with search and filters; all installed packages; CSV / JSON export |
| Connection | Standalone, connected, paused or revoked; connect with a token (Token ID + Token Secret), pause and resume sending, disconnect; the data that goes out, live, collector by collector; delivery statistics (requests, accepted, deferred by the 30-second rule, failed, samples, bytes); the display name suggested for the panel |
| Collectors | Turn collectors on or off, set intervals, see why one has no permission and how to grant it |
| Privacy | Mount points, network interfaces and package names that are never sent (globs) |
| Preview | The JSON of the next report and inventory |
| Logs | Agent log (last 1000 lines) and every settings change |
| Maintenance | Change the administrator password, check for releases, see the network access in effect (read-only) |

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/connection-map-en.jpg" alt="Topology — connection map"><br><sub>Topology — connection map</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/containers-en.jpg" alt="Containers"><br><sub>Containers</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/events-en.jpg" alt="Events"><br><sub>Events</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/connection-en.jpg" alt="Connection"><br><sub>Connection</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/collectors-en.jpg" alt="Collectors"><br><sub>Collectors</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/preview-en.jpg" alt="Preview"><br><sub>Preview</sub></td>
  </tr>
</table>

For remote access, either use an SSH tunnel (`ssh -L 7878:127.0.0.1:7878 server`) or open the UI to chosen
addresses in the configuration file (below).

Forgot the password? `sudo valtopo-agent admin reset-password`

## Configuration file

`config.yaml` sits next to the database and is written with every value commented on installation (and on the first
run when it is missing). It holds what decides how the agent is exposed, so only administrators of the machine can
change it — never a browser session; the UI shows it read-only under **Maintenance**.

| OS | Path |
|---|---|
| Linux | `/var/lib/valtopo-agent/config.yaml` |
| macOS | `/Library/Application Support/Valtopo/Agent/config.yaml` |
| Windows | `C:\ProgramData\Valtopo\Agent\config.yaml` |
| Docker | `/var/lib/valtopo-agent/config.yaml` in the volume, or mount your own and point `VALTOPO_CONFIG` at it |

```yaml
ui:
  enabled: true            # false turns the local UI off (the agent keeps collecting and sending)
  host: 0.0.0.0            # 127.0.0.1 = this machine only (default); 0.0.0.0 / :: = every interface; or one own IP
  port: 7878
  allowed_ips:             # who may connect from other machines; this machine is always allowed
    - 192.168.1.20
    - 10.0.0.0/24
  tls:                     # your own certificate; empty = self-signed, generated once
    cert_file: ""
    key_file: ""
  session_idle: 30m
  session_lifetime: 12h
monitoring:                # usage that becomes an event (0 = off); CPU and memory must stay above it for 90 s
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90
log:
  level: info              # debug, info, warn, error
```

- Any `host` other than loopback serves the UI over **HTTPS only**.
- `allowed_ips` takes single addresses and CIDR ranges (IPv4 and IPv6). **Empty means nobody else**, even with
  `host: 0.0.0.0`; `0.0.0.0/0` and `::/0` allow every address. Connections from other addresses are closed before TLS
  and logged (once an hour per address).
- Unknown keys and invalid values are rejected: the agent does not start and says which line is wrong. Check the file
  with `valtopo-agent config`, then restart the service (`sudo systemctl restart valtopo-agent`,
  `sudo launchctl kickstart -k system/com.valtopo.agent`, `Restart-Service ValtopoAgent`, `docker restart valtopo-agent`).
- The Valtopo server address is not in this file on purpose: it is fixed at build time.
- `host`, `port` and `allowed_ips` can also be given to `run` as `--ui-host`, `--ui-port`, `--ui-allowed-ips` or
  `VALTOPO_UI_HOST`, `VALTOPO_UI_PORT`, `VALTOPO_UI_ALLOWED_IPS` (comma-separated). Flags win over the environment,
  the environment over the file; the same checks apply. Meant for containers, where nothing else needs a file.

## Command line

```
valtopo-agent [--lang <code>] <command>

install [--token-id <id> --token-secret <secret>]
                        install the service; with a token it also connects to Valtopo
run [--ui-host <address>] [--ui-port <port>] [--ui-allowed-ips <list>]
                        run in the foreground (the service runs this)
connect --token-id <id> --token-secret <secret>
                        connect to Valtopo (the connection is optional)
disconnect              disconnect from Valtopo; the agent keeps running standalone
pause | resume          pause or resume sending to Valtopo
check                   send nothing: show what can be collected and what lacks permission
preview                 print the JSON of the next delivery
status                  mode, connection, queue, last error
config                  check config.yaml and show the local UI settings (address, port, allowed IPs)
admin reset-password    generate a new administrator password
uninstall [--purge]     remove the service (--purge also deletes the database)
version
```

The token parts can also come from `VALTOPO_TOKEN_ID` and `VALTOPO_TOKEN_SECRET`, which keeps them out of the process
list; both must be given together. Output language: `--lang`, `VALTOPO_LANG` or the system locale. Logs are always
in English.

## Collectors and permissions

The agent runs without root/administrator rights: as `valtopo-agent` on Linux, `_valtopo` on macOS and the
`NT SERVICE\ValtopoAgent` virtual account on Windows. Details: [docs/collectors.md](docs/collectors.md).

```sh
# Let it see every process (without root)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH
```

> **Docker containers: the `docker` group is root-equivalent.** `sudo usermod -aG docker valtopo-agent` works, but
> anyone who can talk to the Docker API can start a privileged container with the host's `/` mounted, so the agent
> would effectively run as root — the opposite of the model above. The same holds for running the agent as root or,
> on Windows, as LocalSystem. Safer: a read-only socket proxy that allows only `GET /containers/json` and
> `GET /containers/{id}/stats` (point `DOCKER_HOST=unix://…` at it), or rootless Docker/Podman, where the socket only
> carries the rights of the user who owns it. An example is in [docs/collectors.md](docs/collectors.md).

## Protocol

Nothing is sent while the agent is standalone or paused (samples are not even queued). When connected, the agent
sends **at most one request every 30 seconds**; the server rejects anything more frequent. Samples queue
up in a local SQLite outbox in between and go out in batches; when the connection drops, up to 7 days / 50 MB are
kept. Every request is signed with the agent's Ed25519 key, which never leaves the machine. Disconnecting tells the
server (`POST /v1/disconnect`) and deletes the key; the panel keeps the agent's history with the status
"disconnected". See [docs/protocol.md](docs/protocol.md).

## Development

Go 1.27.4+ (no cgo). The web UI needs [Bun](https://bun.sh) only when you change it: its compiled output in
`internal/localui/dist` is committed, so `go build` works on its own.

The quickest way to see the agent and its UI on your own machine:

```sh
make run          # UI on http://127.0.0.1:7878; the admin password is printed once
```

Another agent already on port 7878? `make run LISTEN=127.0.0.1:7879` (or `VALTOPO_UI_LISTEN`) picks another address
for that run without touching `config.yaml`.
`make` lists every shortcut: `make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_…` enrolls with a local Valtopo backend, `make test`,
`make vet`, `make ui` rebuilds the web UI, `make reset` starts over with a fresh local database (`.data/`).
The same steps without make:

```sh
go build -o valtopo-agent ./cmd/valtopo-agent
go test ./...

cd ui && bun install
bun run dev      # Vite dev server on :5178, proxies /api to a running agent (VALTOPO_AGENT_URL)
bun run build    # type-checks and writes ../internal/localui/dist
```

The server address is embedded at build time and cannot be changed at runtime. To try it against a local Valtopo
backend:

```sh
go build -ldflags "-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=http://localhost:8080" -o valtopo-agent ./cmd/valtopo-agent
VALTOPO_DATA_DIR=./.data VALTOPO_TOKEN_ID=vt_id_XXXX VALTOPO_TOKEN_SECRET=vt_sec_YYYY ./valtopo-agent run
```

Plain HTTP is accepted only for `localhost` / `127.0.0.1` / `::1`; every other address must use HTTPS.

Translations live in `internal/i18n/locales/*.json` (command line, errors, collector reasons) and
`ui/src/locales/*.json` (web UI). Every key must exist in all five languages; the tests check the Go catalog.

## Repository layout

```
cmd/valtopo-agent/     command line entry point
internal/
  collector/           one file per collector (platform parts in _linux/_windows/_darwin files)
  engine/              scheduler, delivery loop (30-second rule), enrollment, latest snapshot
  config/              config.yaml: local UI address, port, allowed IPs, TLS, sessions, thresholds, log level
  transport/           HTTPS client, Ed25519 signatures, gzip
  store/               SQLite: settings, identity, outbox, audit log, events
  localui/             JSON API and the embedded web UI (dist/)
  i18n/                message catalog in five languages
  service/             systemd / Windows Service / launchd
  protocol/            protocol types and package digest
  auth/                administrator password (argon2id)
  buildinfo/           version and embedded server address (ldflags)
ui/                    web UI sources (Vue 3, Vite, Tailwind CSS, vue-i18n)
packaging/             install scripts, systemd unit, Dockerfile
docs/                  protocol and collectors
```

Report security issues as described in [SECURITY.md](SECURITY.md). License: [MIT](LICENSE).
