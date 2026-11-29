package localui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// TestEvents reads events in the requested language, filtered by severity.
func TestEvents(t *testing.T) {
	server, handler := newTestServer(t)
	c := &client{t: t, handler: handler}
	c.do(http.MethodGet, "/api/session", nil, false)
	c.do(http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "correct horse battery"}, true)
	ctx := context.Background()
	server.Engine.Emit(ctx, "info", "agent.started", "", i18n.New("event.agentStarted", "version", "1.0"))
	server.Engine.Emit(ctx, "warning", "port.opened", "tcp 0.0.0.0:4444/tcp", i18n.New("event.portOpened", "port", "0.0.0.0:4444/tcp", "process", "nc"))

	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7878/api/events?severity=warning,critical", nil)
	request.Host = "127.0.0.1:7878"
	request.Header.Set("X-Lang", "tr")
	request.Header.Set("X-CSRF-Token", c.csrf)
	for _, cookie := range c.cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var events struct {
		Items  []eventView    `json:"items"`
		Counts map[string]int `json:"counts24h"`
	}
	json.Unmarshal(response.Body.Bytes(), &events)
	if len(events.Items) != 1 || events.Items[0].Message != "Yeni dinleyen port 0.0.0.0:4444/tcp (nc)" || events.Counts["warning"] != 1 || events.Counts["info"] != 1 {
		t.Fatalf("events: %s", response.Body)
	}
	if recorder := (&client{t: t, handler: handler}).do(http.MethodGet, "/api/events", nil, false); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("events without a session: %d", recorder.Code)
	}
}
