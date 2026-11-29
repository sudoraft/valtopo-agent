package engine

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// The connection to Valtopo is optional. Without an enrollment the agent runs standalone: it collects, shows
// everything in the local UI and sends nothing. An enrolled agent can be paused (nothing is queued or sent until it
// is resumed) or disconnected (the server is told, then the identity is deleted).

// Paused reports whether the administrator paused delivery. When the setting cannot be read the agent counts as
// paused: nothing collected during a pause may leave the machine.
func Paused(ctx context.Context, st *store.Store) bool {
	value, err := st.LookupSetting(ctx, keyPaused)
	return err != nil || value == "1"
}

// SetPaused pauses or resumes delivery. While paused, samples are not queued either: nothing collected during the
// pause leaves the machine later.
func SetPaused(ctx context.Context, st *store.Store, paused bool) error {
	value := ""
	if paused {
		value = "1"
	}
	return st.SetSetting(ctx, keyPaused, value)
}

// Disconnect tells the server that this machine leaves Valtopo and deletes the local identity, outbox and package
// state. The server keeps the agent's record (history, inventory link) with the status "disconnected".
//
// The local disconnect always happens, even when the server cannot be reached; notified reports whether the
// server confirmed it. The 30-second rule applies here as well, so a "too soon" answer is waited out (twice at most).
func Disconnect(ctx context.Context, st *store.Store, server string, log *slog.Logger) (notified bool, err error) {
	identity, err := st.Identity(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !identity.Revoked {
		notified = notifyDisconnect(ctx, st, transport.New(server).WithIdentity(identity.AgentID, identity.PrivateKey), log)
	}
	// The local part runs to the end even when the caller's deadline has passed while waiting for the server.
	local := context.WithoutCancel(ctx)
	if err := st.DeleteIdentity(local); err != nil {
		return notified, err
	}
	for _, key := range []string{keyPaused, keyLastError, keyEnvironmentName, keyPending, keyFullPackages, keyDelivery} {
		_ = st.SetSetting(local, key, "")
	}
	log.Info("agent disconnected from Valtopo", "notified", notified)
	return notified, nil
}

// maxDisconnectWait is the longest "too soon" wait a disconnect accepts. The server's slot is 30 seconds; an answer
// asking for more (up to an hour is otherwise honoured) must not keep the administrator, and the delivery lock,
// waiting: the agent then disconnects locally at once.
const maxDisconnectWait = protocol.MinRequestInterval + 5*time.Second

// notifyDisconnect tells the server; true when it confirmed (or already considered the agent gone).
func notifyDisconnect(ctx context.Context, st *store.Store, client *transport.Client, log *slog.Logger) bool {
	for attempt := 0; attempt < 3; attempt++ {
		err := client.Disconnect(ctx)
		var tooSoon *transport.TooSoonError
		if errors.As(err, &tooSoon) && attempt < 2 && tooSoon.RetryAfter <= maxDisconnectWait {
			select {
			case <-ctx.Done():
				log.Warn("gave up waiting for the server; disconnecting locally")
				return false
			case <-time.After(tooSoon.RetryAfter + time.Second):
			}
			continue
		}
		_ = st.SetSetting(context.WithoutCancel(ctx), keyLastRequestAt, time.Now().UTC().Format(time.RFC3339Nano))
		notified := err == nil || errors.Is(err, transport.ErrRevoked)
		if !notified {
			log.Warn("could not tell the server about the disconnect; disconnecting locally", "error", err)
		}
		return notified
	}
	return false
}

// Disconnect runs the package-level Disconnect while holding the delivery lock, so it never races the delivery loop
// for the server's 30-second slot.
func (e *Engine) Disconnect(ctx context.Context) (bool, error) {
	e.sending.Lock()
	defer e.sending.Unlock()
	return Disconnect(ctx, e.Store, e.Server, e.Log)
}
