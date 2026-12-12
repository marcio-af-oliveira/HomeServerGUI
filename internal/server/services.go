package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/services"
)

// serviceGroups may start, stop, restart, enable and disable services and read
// their logs, besides the root group: sudo/wheel members can already run
// systemctl as root from a shell. Listing is open to every signed-in user.
var serviceGroups = []string{"sudo", "wheel"}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var se *services.Error
	if errors.As(err, &se) {
		switch se.Kind {
		case services.KindInvalid:
			status = http.StatusBadRequest
		case services.KindNotFound:
			status = http.StatusNotFound
		case services.KindProtected:
			status = http.StatusForbidden
		case services.KindUnavailable:
			status = http.StatusServiceUnavailable
		}
	}
	writeError(w, status, err.Error())
}

// handleServicesList lists the systemd services, or says why it cannot.
func (s *Server) handleServicesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if ok, reason := s.svcManager.Available(); !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"available": false,
			"reason":    reason,
			"services":  []services.Service{},
		})
		return
	}

	list, err := s.svcManager.List()
	if err != nil {
		writeServiceError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"available": true,
		"services":  list,
		"self":      services.SelfUnit,
	})
}

// handleServiceAction runs start, stop, restart, enable or disable on a service
// and returns its state afterwards.
func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Action string `json:"action"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Stopping or restarting a service can take a while.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	name, user := r.PathValue("name"), sessionFrom(r).Username
	res, err := s.svcManager.Perform(name, req.Action)
	if err != nil {
		log.Printf("services: %s: %s %s failed: %v", user, req.Action, name, err)
		writeServiceError(w, err)
		return
	}
	log.Printf("services: %s ran %s on %s", user, req.Action, name)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"action":     req.Action,
		"service":    res.Service,
		"restarting": res.Restarting,
	})
}

// handleServiceLogs returns the last lines of a service's journal.
func (s *Server) handleServiceLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	lines := services.DefaultLogLines
	if v := r.URL.Query().Get("lines"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "lines must be a positive number")
			return
		}
		lines = n
	}

	out, err := s.svcManager.Logs(r.PathValue("name"), lines)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write([]byte(out))
}
