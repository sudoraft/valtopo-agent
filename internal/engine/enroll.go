package engine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"runtime"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/buildinfo"
	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// Enrollment is the result of enrolling: the stored identity and the environment name shown after installation.
type Enrollment struct {
	Identity        *store.Identity
	EnvironmentName string
}

// Enroll generates a new Ed25519 key pair and enrolls with the server using an enrollment token, given as its two
// parts: the Token ID (vt_id_…) and the Token Secret (vt_sec_…). The private key never leaves the machine; only the
// public key is sent. Neither token part is stored. Enrolling again (with a new token) replaces the previous
// identity, outbox and package state, and the new enrollment starts with the full package list.
func Enroll(ctx context.Context, st *store.Store, server, tokenID, tokenSecret string) (*Enrollment, error) {
	tokenID, tokenSecret, err := CheckToken(tokenID, tokenSecret)
	if err != nil {
		return nil, err
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	encoded, err := transport.EncodePublicKey(publicKey)
	if err != nil {
		return nil, err
	}
	machineID, err := collector.MachineID(ctx)
	if err != nil {
		return nil, err
	}
	response, err := transport.New(server).Enroll(ctx, protocol.EnrollRequest{
		TokenID: tokenID, TokenSecret: tokenSecret, PublicKey: encoded, Hostname: collector.Hostname(), MachineID: machineID,
		Platform: runtime.GOOS, Arch: collector.Arch(), AgentVersion: buildinfo.Version,
		DisplayName: st.Setting(ctx, KeyDisplayName, ""),
	})
	if err != nil {
		return nil, err
	}
	// Identifiers are printed in the administrator's terminal and stored: anything but a plain ID is rejected.
	if !transport.IsPlainID(response.AgentID) || (response.EnvironmentID != "" && !transport.IsPlainID(response.EnvironmentID)) {
		return nil, i18n.New("error.noAgentId")
	}
	response.EnvironmentName = transport.CleanText(response.EnvironmentName, 200)
	if err := st.DeleteIdentity(ctx); err != nil {
		return nil, err
	}
	identity := &store.Identity{AgentID: response.AgentID, EnvironmentID: response.EnvironmentID, PrivateKey: privateKey, PublicKey: encoded, Server: server}
	if err := st.SaveIdentity(ctx, identity); err != nil {
		return nil, err
	}
	settings := map[string]string{keyPending: "1", keyFullPackages: "1", keyLastError: "", keyLastRequestAt: "", keyEnvironmentName: response.EnvironmentName, keyDelivery: ""}
	for key, value := range settings {
		if err := st.SetSetting(ctx, key, value); err != nil {
			return nil, err
		}
	}
	return &Enrollment{Identity: identity, EnvironmentName: response.EnvironmentName}, nil
}

// CheckToken trims both token parts and checks their format, so an obvious typo is caught before anything is sent.
// It returns the trimmed values.
func CheckToken(tokenID, tokenSecret string) (string, string, error) {
	tokenID, tokenSecret = strings.TrimSpace(tokenID), strings.TrimSpace(tokenSecret)
	if tokenID == "" || tokenSecret == "" {
		return "", "", i18n.New("error.tokenPair")
	}
	if !strings.HasPrefix(tokenID, protocol.TokenIDPrefix) || len(tokenID) <= len(protocol.TokenIDPrefix) || len(tokenID) > protocol.TokenIDMaxLen {
		return "", "", i18n.New("error.tokenIdFormat")
	}
	if !strings.HasPrefix(tokenSecret, protocol.TokenSecretPrefix) || len(tokenSecret) <= len(protocol.TokenSecretPrefix) || len(tokenSecret) > protocol.TokenSecretMaxLen {
		return "", "", i18n.New("error.tokenSecretFormat")
	}
	return tokenID, tokenSecret, nil
}
