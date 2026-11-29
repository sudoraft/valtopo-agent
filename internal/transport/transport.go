// Package transport is the HTTPS client for the Valtopo server: JSON + gzip bodies, Ed25519 signatures and error
// classification. The agent only connects outbound; the server cannot connect to the agent, and nothing in a
// response can make the agent run a command.
package transport

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sudoraft/valtopo-agent/internal/buildinfo"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// Errors returned by the server, as localizable catalog messages (compare with errors.Is).
var (
	// ErrRevoked means the agent was revoked in the panel (410). The agent stops sending.
	ErrRevoked = i18n.New("error.revoked")
	// ErrUnauthorized means the server rejected the signature (401).
	ErrUnauthorized = i18n.New("error.unauthorized")
	// ErrEnrollDenied means the Token ID or Token Secret is wrong, or the token expired, was revoked or is used up
	// (401 on enroll).
	ErrEnrollDenied = i18n.New("error.enrollDenied")
	// ErrClockSkew means the machine clock is more than 5 minutes away from the server's.
	ErrClockSkew = i18n.New("error.clockSkew")
	// ErrBadResponse means the answer was not in the server's envelope: something between the agent and Valtopo (a
	// captive portal, a filtering proxy, an error page) answered instead. Nothing counts as delivered.
	ErrBadResponse = i18n.New("error.badResponse")
	// ErrIPDenied means the server does not accept requests from this machine's IP address: it is not on the
	// token's allowed IP list (403 AGENT_IP_DENIED, on enroll and on every signed request). Match it with
	// errors.Is; the error itself is an *IPDeniedError that carries the address the server saw.
	ErrIPDenied = i18n.New("error.ipDenied")
)

// IPDeniedError is the 403 AGENT_IP_DENIED answer. The allowed IP list is set per token in the panel and can be
// changed at any time, so the agent keeps its queue and tries again later.
type IPDeniedError struct {
	// IP is the address the server saw (the public address behind NAT); empty when the server did not send a valid
	// one.
	IP string
}

// Error returns the English text.
func (e *IPDeniedError) Error() string { return e.Message().Error() }

// Message returns the localizable form of the error, with the IP address when it is known.
func (e *IPDeniedError) Message() *i18n.Message {
	if e.IP == "" {
		return ErrIPDenied
	}
	return i18n.New("error.ipDeniedAt", "ip", e.IP)
}

// Unwrap exposes the catalog message, so i18n.Localize and errors.As(*i18n.Message) see the localized text.
func (e *IPDeniedError) Unwrap() error { return e.Message() }

// Is makes errors.Is(err, ErrIPDenied) true whether or not the IP is known.
func (e *IPDeniedError) Is(target error) bool { return target == ErrIPDenied }

// TooSoonError means the server found the request too early (429) and says how long to wait.
type TooSoonError struct {
	RetryAfter time.Duration
}

// Error returns the English text.
func (e *TooSoonError) Error() string { return e.Message().Error() }

// Message returns the localizable form of the error.
func (e *TooSoonError) Message() *i18n.Message {
	return i18n.New("error.tooSoon", "seconds", strconv.Itoa(int(e.RetryAfter/time.Second)))
}

// HTTPError is a server error that has no specific meaning for the agent.
type HTTPError struct {
	Status int
	Code   string
}

// Error returns the English text.
func (e *HTTPError) Error() string { return e.Message().Error() }

// Message returns the localizable form of the error.
func (e *HTTPError) Message() *i18n.Message {
	return i18n.New("error.http", "status", strconv.Itoa(e.Status), "code", e.Code)
}

// Permanent reports whether repeating the same request is pointless (validation errors). Only an answer in the
// server's envelope counts: a bare 400 or 413 from a proxy on the way must not make the agent drop queued data.
func (e *HTTPError) Permanent() bool {
	if e.Code == "" {
		return false
	}
	return e.Status == http.StatusBadRequest || e.Status == http.StatusRequestEntityTooLarge || e.Status == http.StatusUnsupportedMediaType
}

// networkError is a request that got no answer (DNS, TCP, TLS, timeout). Its text holds names the other side chose,
// such as the host names of a certificate that does not match, so it is cleaned before anyone prints or stores it.
type networkError struct {
	err error
}

// Error returns the cleaned text.
func (e *networkError) Error() string { return CleanText(e.err.Error(), maxErrorText) }

// Unwrap exposes the cause, so errors.Is still finds context.Canceled and the like.
func (e *networkError) Unwrap() error { return e.err }

// maxErrorText caps the length of an error text taken from outside the catalog.
const maxErrorText = 300

// Describe returns a localizable message for any error the client can return; network errors get "error.network".
func Describe(err error) *i18n.Message {
	var tooSoon *TooSoonError
	var ipDenied *IPDeniedError
	var httpErr *HTTPError
	var message *i18n.Message
	switch {
	case errors.As(err, &tooSoon):
		return tooSoon.Message()
	case errors.As(err, &ipDenied):
		return ipDenied.Message()
	case errors.As(err, &httpErr):
		return httpErr.Message()
	case errors.As(err, &message):
		return message
	default:
		return i18n.New("error.network", "detail", CleanText(err.Error(), maxErrorText))
	}
}

// Client talks to the server.
type Client struct {
	base    string
	http    *http.Client
	agentID string
	key     ed25519.PrivateKey
	// sent is the size of the last request body as it went over the wire (after gzip).
	sent int
}

// LastRequestBytes is the wire size of the last request body.
func (c *Client) LastRequestBytes() int { return c.sent }

// compressAbove is the body size above which gzip is used; compressing smaller bodies gains nothing.
const compressAbove = 1024

// Limits on what is read from an answer, so whatever answers on the server's behalf cannot exhaust the agent's
// memory.
const (
	maxResponseBytes       = 1 << 20
	maxResponseHeaderBytes = 64 << 10
)

// New creates a client for the server address. TLS below 1.2 is refused and redirects are not followed, so a signed
// body is never sent to another address. HTTPS_PROXY is honoured for corporate networks.
func New(base string) *Client {
	return &Client{
		base: base,
		http: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				Proxy:                  http.ProxyFromEnvironment,
				TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
				TLSHandshakeTimeout:    15 * time.Second,
				IdleConnTimeout:        90 * time.Second,
				MaxIdleConns:           2,
				MaxResponseHeaderBytes: maxResponseHeaderBytes,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// WithIdentity returns a copy that signs requests with the agent ID and private key.
func (c *Client) WithIdentity(agentID string, key ed25519.PrivateKey) *Client {
	copy := *c
	copy.agentID, copy.key = agentID, key
	return &copy
}

// Enroll enrolls the agent with an enrollment token.
func (c *Client) Enroll(ctx context.Context, request protocol.EnrollRequest) (*protocol.EnrollResponse, error) {
	var response protocol.EnrollResponse
	return &response, c.post(ctx, protocol.PathEnroll, request, false, &response)
}

// Report sends a batch of samples.
func (c *Client) Report(ctx context.Context, request protocol.ReportRequest) (*protocol.ReportResponse, error) {
	var response protocol.ReportResponse
	return &response, c.post(ctx, protocol.PathReport, request, true, &response)
}

// Inventory sends host information and the package diff.
func (c *Client) Inventory(ctx context.Context, request protocol.InventoryRequest) (*protocol.InventoryResponse, error) {
	var response protocol.InventoryResponse
	return &response, c.post(ctx, protocol.PathInventory, request, true, &response)
}

// Disconnect tells the server that the administrator of this machine disconnected the agent.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.post(ctx, protocol.PathDisconnect, struct{}{}, true, nil)
}

// EncodeBody marshals the payload and compresses it when worthwhile; the second value reports whether gzip was used.
func EncodeBody(payload any) ([]byte, bool, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}
	if len(raw) <= compressAbove {
		return raw, false, nil
	}
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(raw); err != nil {
		return nil, false, err
	}
	if err := writer.Close(); err != nil {
		return nil, false, err
	}
	return buffer.Bytes(), true, nil
}

// SignaturePayload is the signed text: METHOD \n PATH \n TIMESTAMP \n hex(sha256(body as sent on the wire)).
func SignaturePayload(method, path, timestamp string, body []byte) []byte {
	digest := sha256.Sum256(body)
	return []byte(method + "\n" + path + "\n" + timestamp + "\n" + hex.EncodeToString(digest[:]))
}

// EncodePublicKey encodes the public key for enrollment: "ed25519:" + Base64(SPKI DER).
func EncodePublicKey(key ed25519.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return "", err
	}
	return "ed25519:" + base64.StdEncoding.EncodeToString(der), nil
}

// post sends the body and unwraps the response envelope.
func (c *Client) post(ctx context.Context, path string, payload any, signed bool, out any) error {
	body, compressed, err := EncodeBody(payload)
	if err != nil {
		return err
	}
	c.sent = len(body)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", buildinfo.UserAgent())
	if compressed {
		request.Header.Set("Content-Encoding", "gzip")
	}
	if signed {
		if c.key == nil || c.agentID == "" {
			return i18n.New("error.notEnrolled")
		}
		timestamp := time.Now().UTC().Format(time.RFC3339)
		signature := ed25519.Sign(c.key, SignaturePayload(http.MethodPost, path, timestamp, body))
		request.Header.Set("X-Valtopo-Agent", c.agentID)
		request.Header.Set("X-Valtopo-Timestamp", timestamp)
		request.Header.Set("X-Valtopo-Signature", base64.StdEncoding.EncodeToString(signature))
	}
	response, err := c.http.Do(request)
	if err != nil {
		return &networkError{err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return &networkError{err: err}
	}
	var envelope protocol.Envelope[json.RawMessage]
	parseErr := json.Unmarshal(data, &envelope)
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		// A success is believed only in the server's envelope. A bare "200 OK" (a captive portal, a proxy's block
		// page) would otherwise count as a delivery and the queued samples would be deleted unsent.
		if parseErr != nil || envelope.MessageCode == "" {
			return ErrBadResponse
		}
		if len(envelope.Data) == 0 || out == nil {
			return nil
		}
		if json.Unmarshal(envelope.Data, out) != nil {
			return ErrBadResponse
		}
		return nil
	case response.StatusCode == http.StatusGone:
		return ErrRevoked
	case response.StatusCode == http.StatusTooManyRequests:
		return &TooSoonError{RetryAfter: retryAfter(response.Header.Get("Retry-After"))}
	case response.StatusCode == http.StatusUnauthorized && envelope.MessageCode == "AGENT_CLOCK_SKEW":
		return ErrClockSkew
	case response.StatusCode == http.StatusUnauthorized && envelope.MessageCode == "AGENT_ENROLL_DENIED":
		return ErrEnrollDenied
	case response.StatusCode == http.StatusUnauthorized:
		return ErrUnauthorized
	case response.StatusCode == http.StatusForbidden && envelope.MessageCode == "AGENT_IP_DENIED":
		return &IPDeniedError{IP: deniedIP(envelope.Error)}
	default:
		return &HTTPError{Status: response.StatusCode, Code: CleanText(envelope.MessageCode, 64)}
	}
}

// deniedIP reads error.ip from an AGENT_IP_DENIED envelope. Only a valid IP address is kept, so whatever answers on
// the server's behalf cannot put arbitrary text into the terminal or the local UI.
func deniedIP(detail json.RawMessage) string {
	var parsed protocol.ErrorDetail
	if len(detail) == 0 || json.Unmarshal(detail, &parsed) != nil {
		return ""
	}
	address, err := netip.ParseAddr(strings.TrimSpace(parsed.IP))
	if err != nil {
		return ""
	}
	return address.Unmap().WithZone("").String()
}

// maxRetryAfter caps the wait a server may ask for. A larger value would otherwise overflow time.Duration into a
// negative wait and make the agent resend at once, in a loop.
const maxRetryAfter = time.Hour

// retryAfter parses the Retry-After header (seconds); a missing or malformed value means one minute and a value
// above maxRetryAfter is capped.
func retryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return time.Minute
	}
	if seconds > int(maxRetryAfter/time.Second) {
		return maxRetryAfter
	}
	return time.Duration(seconds) * time.Second
}

// CleanText drops control and formatting characters (ANSI/OSC escape sequences, bidi overrides) from text the
// server sent and shortens it to limit runes. Such text is printed in an administrator's terminal and written to
// logs; a compromised server must not be able to inject terminal escape sequences through it.
func CleanText(value string, limit int) string {
	var builder strings.Builder
	count := 0
	for _, r := range value {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if count == limit {
			break
		}
		builder.WriteRune(r)
		count++
	}
	return builder.String()
}

// IsPlainID reports whether value looks like an identifier the server issues (letters, digits and dashes, at most
// 64 characters).
func IsPlainID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}
