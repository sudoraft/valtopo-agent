package transport

import (
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// TestSignedRequest checks that the server sees a valid signature and a gzip body, and that 429/410 responses map to
// the right errors.
func TestSignedRequest(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		payload := SignaturePayload(r.Method, r.URL.Path, r.Header.Get("X-Valtopo-Timestamp"), raw)
		signature, _ := base64.StdEncoding.DecodeString(r.Header.Get("X-Valtopo-Signature"))
		if !ed25519.Verify(publicKey, payload, signature) || r.Header.Get("X-Valtopo-Agent") != "agent-1" {
			t.Error("signature did not verify")
		}
		if r.Header.Get("Content-Encoding") == "gzip" {
			reader, err := gzip.NewReader(strings.NewReader(string(raw)))
			if err != nil {
				t.Error("could not decompress gzip")
			} else {
				io.ReadAll(reader)
			}
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "12")
		}
		w.WriteHeader(status)
		w.Write([]byte(`{"code":200,"messageCode":"AGENT_REPORT_ACCEPTED","data":{"accepted":1,"nextRequestSec":30}}`))
	}))
	defer server.Close()
	client := New(server.URL).WithIdentity("agent-1", privateKey)
	samples := make([]protocol.Sample, 50)
	for i := range samples {
		samples[i] = protocol.Sample{At: time.Now(), CPU: &protocol.CPU{Usage: 10}}
	}
	response, err := client.Report(context.Background(), protocol.ReportRequest{Samples: samples})
	if err != nil || response.Accepted != 1 {
		t.Fatalf("report failed: %v", err)
	}
	status = http.StatusTooManyRequests
	_, err = client.Report(context.Background(), protocol.ReportRequest{})
	var tooSoon *TooSoonError
	if !errorsAs(err, &tooSoon) || tooSoon.RetryAfter != 12*time.Second {
		t.Fatalf("429 should be a TooSoonError: %v", err)
	}
	status = http.StatusGone
	if _, err = client.Report(context.Background(), protocol.ReportRequest{}); err != ErrRevoked {
		t.Fatalf("410 should be ErrRevoked: %v", err)
	}
}

// TestEncodePublicKey checks the SPKI DER encoding (the server parses it with x509.ParsePKIXPublicKey).
func TestEncodePublicKey(t *testing.T) {
	publicKey, _, _ := ed25519.GenerateKey(rand.Reader)
	encoded, err := EncodePublicKey(publicKey)
	if err != nil || !strings.HasPrefix(encoded, "ed25519:MCowBQYDK2VwAyEA") {
		t.Fatalf("unexpected format: %s %v", encoded, err)
	}
	der, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, "ed25519:"))
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil || !parsed.(ed25519.PublicKey).Equal(publicKey) {
		t.Fatal("key did not round-trip")
	}
}

// TestIPDenied checks that 403 AGENT_IP_DENIED becomes an IPDeniedError on enroll and on signed requests, that the
// IP from error.ip is kept only when it is a valid address, and that the error localizes with the IP.
func TestIPDenied(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	body := `{"code":403,"messageCode":"AGENT_IP_DENIED","message":"AGENT_IP_DENIED","error":{"ip":"198.51.100.7"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(body))
	}))
	defer server.Close()

	_, err := New(server.URL).Enroll(context.Background(), protocol.EnrollRequest{TokenID: "vt_id_x", TokenSecret: "vt_sec_y"})
	var denied *IPDeniedError
	if !errorsAs(err, &denied) || denied.IP != "198.51.100.7" || !errors.Is(err, ErrIPDenied) {
		t.Fatalf("403 AGENT_IP_DENIED on enroll should be an IPDeniedError with the IP: %#v", err)
	}
	if got := i18n.Localize("en", err); !strings.Contains(got, "198.51.100.7") {
		t.Fatalf("the localized error must include the IP: %q", got)
	}
	if got := Describe(err); got.Key != "error.ipDeniedAt" || got.Args["ip"] != "198.51.100.7" {
		t.Fatalf("Describe must keep the IP: %+v", got)
	}

	client := New(server.URL).WithIdentity("agent-1", privateKey)
	body = `{"code":403,"messageCode":"AGENT_IP_DENIED","message":"AGENT_IP_DENIED","error":{"ip":"\u001b[31mnot an ip"}}`
	_, err = client.Report(context.Background(), protocol.ReportRequest{})
	if !errorsAs(err, &denied) || denied.IP != "" || !errors.Is(err, ErrIPDenied) {
		t.Fatalf("an invalid error.ip must be dropped: %#v", err)
	}
	if got := Describe(err); got.Key != "error.ipDenied" {
		t.Fatalf("without an IP the generic message is used: %+v", got)
	}

	body = `{"code":403,"messageCode":"AGENT_IP_DENIED","error":{"ip":"::ffff:203.0.113.10"}}`
	if _, err = client.Inventory(context.Background(), protocol.InventoryRequest{}); !errorsAs(err, &denied) || denied.IP != "203.0.113.10" {
		t.Fatalf("an IPv4-mapped address should be shown as IPv4: %#v", err)
	}

	body = `{"code":403,"messageCode":"FORBIDDEN"}`
	var httpErr *HTTPError
	if err = client.Disconnect(context.Background()); !errorsAs(err, &httpErr) || errors.Is(err, ErrIPDenied) {
		t.Fatalf("other 403 answers stay generic HTTP errors: %#v", err)
	}
}

// TestSuccessNeedsEnvelope checks that a 2xx answer that is not the server's envelope (a captive portal or a
// proxy's page) is an error and not a delivery, and that a bare 400 from such a box is not a permanent rejection.
func TestSuccessNeedsEnvelope(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	status, body := http.StatusOK, "<html>Sign in to the network</html>"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	client := New(server.URL).WithIdentity("agent-1", privateKey)
	for _, body = range []string{"<html>Sign in to the network</html>", "", "{}", `{"ok":true}`, `{"messageCode":"AGENT_REPORT_ACCEPTED","data":"x"}`} {
		if _, err := client.Report(context.Background(), protocol.ReportRequest{}); !errors.Is(err, ErrBadResponse) {
			t.Errorf("a 200 with body %q must be ErrBadResponse, got %v", body, err)
		}
	}
	body = "<html>Sign in to the network</html>"
	if err := client.Disconnect(context.Background()); !errors.Is(err, ErrBadResponse) {
		t.Errorf("a disconnect must not count as confirmed either: %v", err)
	}

	status, body = http.StatusBadRequest, "<html>400 Bad Request</html>"
	_, err := client.Report(context.Background(), protocol.ReportRequest{})
	var httpErr *HTTPError
	if !errorsAs(err, &httpErr) || httpErr.Permanent() {
		t.Fatalf("a 400 without the envelope must not be permanent: %#v", err)
	}
	body = `{"code":400,"messageCode":"VALIDATION_ERROR"}`
	if _, err = client.Report(context.Background(), protocol.ReportRequest{}); !errorsAs(err, &httpErr) || !httpErr.Permanent() {
		t.Fatalf("the server's own 400 is permanent: %#v", err)
	}
}

// roundTrip is an http.RoundTripper made of a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// TestNetworkErrorIsCleaned checks that text chosen by the other side of a failed connection (the names in a
// certificate, for example) cannot carry terminal escape sequences into the CLI output or the stored last error.
func TestNetworkErrorIsCleaned(t *testing.T) {
	_, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	client := New("https://agent.example").WithIdentity("agent-1", privateKey)
	client.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("x509: certificate is valid for \x1b]0;owned\x07evil\u202e.example, not agent.example")
	})
	_, err := client.Report(context.Background(), protocol.ReportRequest{})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, text := range []string{err.Error(), i18n.Localize("tr", err), Describe(err).Error()} {
		if strings.ContainsAny(text, "\x1b\x07\u202e") || !strings.Contains(text, "evil.example") {
			t.Errorf("the error text was not cleaned: %q", text)
		}
	}
	client.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) { return nil, context.Canceled })
	if _, err = client.Report(context.Background(), protocol.ReportRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the cause must stay reachable: %v", err)
	}
}
