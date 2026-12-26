package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/auth"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/config"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/terminal"
)

// terminalTestServer builds a Server suitable for handler-level tests.
func terminalTestServer(t *testing.T) *Server {
	t.Helper()
	srv, err := New(config.DefaultConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return srv
}

// withSession attaches an authenticated session to the request, as the
// authMiddleware would in production.
func withSession(r *http.Request, username string) *http.Request {
	sess := &auth.Session{Username: username, UID: 1000, Home: "/home/" + username}
	return r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
}

func TestParseTerminalDim(t *testing.T) {
	tests := []struct {
		raw  string
		want uint16
	}{
		{"", 80}, {"120", 120}, {"2", 2}, {"500", 500},
		{"1", 80}, {"501", 80}, {"abc", 80}, {"-5", 80},
	}
	for _, tt := range tests {
		if got := parseTerminalDim(tt.raw, 80); got != tt.want {
			t.Errorf("parseTerminalDim(%q) = %d, want %d", tt.raw, got, tt.want)
		}
	}
}

func TestTerminalCreateDisabled(t *testing.T) {
	srv := terminalTestServer(t)
	srv.cfgMu.Lock()
	srv.cfg.Features.Terminal = false
	srv.cfgMu.Unlock()

	r := httptest.NewRequest(http.MethodPost, "/api/terminal", nil)
	r = withSession(r, "someone")
	w := httptest.NewRecorder()
	srv.handleTerminalCreate(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("disabled feature: status = %d, want 403", w.Code)
	}
}

func TestTerminalCreateMethodNotAllowed(t *testing.T) {
	srv := terminalTestServer(t)
	r := httptest.NewRequest(http.MethodGet, "/api/terminal", nil)
	r = withSession(r, "someone")
	w := httptest.NewRecorder()
	srv.handleTerminalCreate(w, r)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET on create: status = %d, want 405", w.Code)
	}
}

func TestTerminalCreateUnauthenticated(t *testing.T) {
	srv := terminalTestServer(t)
	r := httptest.NewRequest(http.MethodPost, "/api/terminal", nil)
	w := httptest.NewRecorder()
	srv.handleTerminalCreate(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("no session: status = %d, want 401", w.Code)
	}
}

func TestTerminalInputValidation(t *testing.T) {
	srv := terminalTestServer(t)

	// Invalid JSON body.
	r := httptest.NewRequest(http.MethodPost, "/api/terminal/input", strings.NewReader("{nope"))
	r = withSession(r, "someone")
	w := httptest.NewRecorder()
	srv.handleTerminalInput(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("invalid body: status = %d, want 400", w.Code)
	}

	// Valid JSON but unknown session ID.
	body, _ := json.Marshal(terminalInputPayload{ID: "missing", Data: "ls"})
	r = httptest.NewRequest(http.MethodPost, "/api/terminal/input", strings.NewReader(string(body)))
	r = withSession(r, "someone")
	w = httptest.NewRecorder()
	srv.handleTerminalInput(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", w.Code)
	}
}

func TestTerminalResizeValidation(t *testing.T) {
	srv := terminalTestServer(t)

	body, _ := json.Marshal(terminalResizePayload{ID: "missing", Cols: 80, Rows: 24})
	r := httptest.NewRequest(http.MethodPost, "/api/terminal/resize", strings.NewReader(string(body)))
	r = withSession(r, "someone")
	w := httptest.NewRecorder()
	srv.handleTerminalResize(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", w.Code)
	}
}

// TestTerminalStreamCleanupOnClientDisconnect verifies that when the client
// goes away (e.g. the browser opens a new terminal session and closes the
// old SSE stream), the session is removed promptly even if the shell is idle
// and produces no output.
func TestTerminalStreamCleanupOnClientDisconnect(t *testing.T) {
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no PTY support in this environment")
	}
	srv := terminalTestServer(t)

	acct := terminal.Account{Username: "tester", Shell: "/bin/sh", Home: "/"}
	sess, err := srv.terminals.Create("someone", acct, 80, 24)
	if err != nil {
		t.Skipf("cannot open PTY: %v", err)
	}
	// Always release the session, including on test failure.
	t.Cleanup(func() { srv.terminals.CloseAll() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := withSession(httptest.NewRequest(http.MethodGet, "/api/terminal/stream?id="+sess.ID, nil).WithContext(ctx), "someone")
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.handleTerminalStream(w, r)
		close(done)
	}()

	// Give the handler time to settle into its blocking read, then
	// simulate the client disconnecting.
	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stream handler did not return after client disconnect")
	}
	if got := srv.terminals.Get(sess.ID, "someone"); got != nil {
		t.Error("session must be removed after client disconnect")
	}
}

func TestTerminalStreamUnknownSession(t *testing.T) {
	srv := terminalTestServer(t)
	r := httptest.NewRequest(http.MethodGet, "/api/terminal/stream?id=missing", nil)
	r = withSession(r, "someone")
	w := httptest.NewRecorder()
	srv.handleTerminalStream(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", w.Code)
	}
}
