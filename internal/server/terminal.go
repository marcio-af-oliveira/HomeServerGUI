package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/terminal"
)

// terminalIDPayload identifies a live terminal session.
type terminalIDPayload struct {
	ID string `json:"id"`
}

// terminalInputPayload is a keystroke batch for the shell.
type terminalInputPayload struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

// terminalResizePayload changes the PTY window size.
type terminalResizePayload struct {
	ID   string `json:"id"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

func (s *Server) terminalEnabled() bool {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg.Features.Terminal
}

// handleTerminalCreate starts a shell, on a PTY, as the signed-in user.
func (s *Server) handleTerminalCreate(w http.ResponseWriter, r *http.Request) {
	if !s.terminalEnabled() {
		writeError(w, http.StatusForbidden, "The terminal feature is disabled")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sess := sessionFrom(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	acct, err := terminal.AccountForUser(sess.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Cannot resolve account: "+err.Error())
		return
	}

	cols := parseTerminalDim(r.URL.Query().Get("cols"), terminal.DefaultCols)
	rows := parseTerminalDim(r.URL.Query().Get("rows"), terminal.DefaultRows)

	ts, err := s.terminals.Create(sess.Username, acct, cols, rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to start terminal: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, terminalIDPayload{ID: ts.ID})
}

// handleTerminalStream streams raw PTY output to the browser over SSE until
// the shell exits or the client disconnects.
func (s *Server) handleTerminalStream(w http.ResponseWriter, r *http.Request) {
	if !s.terminalEnabled() {
		writeError(w, http.StatusForbidden, "The terminal feature is disabled")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	sess := sessionFrom(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	ts := s.terminals.Get(r.URL.Query().Get("id"), sess.Username)
	if ts == nil {
		writeError(w, http.StatusNotFound, "Terminal session not found")
		return
	}

	setSSEHeaders(w)
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}
	// A terminal stream outlives the server-wide WriteTimeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	// When the client disconnects (e.g. the browser opens a new session and
	// closes this stream), r.Context is canceled, but the blocking Read below
	// would not notice while the shell is idle. Close the session to unblock
	// the read so cleanup happens promptly instead of leaking a shell.
	watchdogDone := make(chan struct{})
	defer close(watchdogDone)
	go func() {
		select {
		case <-watchdogDone:
		case <-r.Context().Done():
			ts.Close()
		}
	}()

	buf := make([]byte, 4096)
	for {
		n, err := ts.Read(buf)
		if n > 0 {
			if !writeSSEEvent(w, flusher, "out", map[string]string{"out": string(buf[:n])}) {
				break
			}
		}
		if err != nil {
			break
		}
	}
	_ = writeSSEEvent(w, flusher, "exit", map[string]string{})
	s.terminals.Remove(ts.ID)
}

// handleTerminalInput forwards keystrokes to the shell.
func (s *Server) handleTerminalInput(w http.ResponseWriter, r *http.Request) {
	if !s.terminalEnabled() {
		writeError(w, http.StatusForbidden, "The terminal feature is disabled")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var payload terminalInputPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	sess := sessionFrom(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	ts := s.terminals.Get(payload.ID, sess.Username)
	if ts == nil {
		writeError(w, http.StatusNotFound, "Terminal session not found")
		return
	}
	if _, err := ts.Write([]byte(payload.Data)); err != nil {
		writeError(w, http.StatusConflict, "Terminal is closed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleTerminalResize updates the PTY window size.
func (s *Server) handleTerminalResize(w http.ResponseWriter, r *http.Request) {
	if !s.terminalEnabled() {
		writeError(w, http.StatusForbidden, "The terminal feature is disabled")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var payload terminalResizePayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	sess := sessionFrom(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	ts := s.terminals.Get(payload.ID, sess.Username)
	if ts == nil {
		writeError(w, http.StatusNotFound, "Terminal session not found")
		return
	}
	if err := ts.Resize(payload.Cols, payload.Rows); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// parseTerminalDim parses a terminal dimension query value with a fallback.
func parseTerminalDim(raw string, fallback uint16) uint16 {
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || n < 2 || n > 500 {
		return fallback
	}
	return uint16(n)
}
