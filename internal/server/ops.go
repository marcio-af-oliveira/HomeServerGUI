package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/disks"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/network"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, maxBytes int64, dst interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return false
	}
	return true
}

func (s *Server) handlePackagesClean(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		IncludeCache bool `json:"include_cache"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	flush, ok := w.(http.Flusher)
	if !ok {
		res := s.pkgManager.Clean(req.IncludeCache)
		if res.Output != "" {
			_, _ = io.WriteString(w, res.Output)
		}
		if !res.Success {
			_, _ = io.WriteString(w, "\nERROR: "+res.Error+"\n")
		}
		return
	}

	_, _ = io.WriteString(w, "Starting package cleanup...\n")
	flush.Flush()
	err := s.pkgManager.CleanStream(w, req.IncludeCache)
	if err == nil {
		_, _ = io.WriteString(w, "\nCleanup finished successfully.\n")
	} else {
		_, _ = io.WriteString(w, "\nCleanup failed: "+err.Error()+"\n")
	}
	flush.Flush()
	s.pkgManager.RefreshStatus(false)
}

func (s *Server) handleSystemNetwork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	interfaces, primary, err := network.HostNetwork()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"interfaces": interfaces,
		"primary":    primary,
	})
}

func (s *Server) handleDisksCreatePartition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req disks.CreatePartitionRequest
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.CreatePartition(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleDisksDeletePartition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req disks.DeletePartitionRequest
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.DeletePartition(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleDisksFormatPartition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req disks.FormatPartitionRequest
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.FormatPartition(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleDisksSetLabel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req disks.SetLabelRequest
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.SetLabel(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleDisksSetPartName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		Partition string `json:"partition"`
		Name      string `json:"name"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.SetPartitionName(req.Partition, req.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleDisksTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"format_tools": s.diskManager.FormatToolAvailability(),
	})
}

func (s *Server) handleDisksPermissions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		Path  string `json:"path"`
		Mode  string `json:"mode"`
		Owner string `json:"owner"`
	}
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}
	if err := s.diskManager.EnsureMountPointPermissions(req.Path, req.Mode, req.Owner); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleServices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !s.serviceManager.Available() {
		writeError(w, http.StatusNotImplemented, "systemd is not available on this host")
		return
	}
	units, err := s.serviceManager.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"services": units})
}

func (s *Server) handleServiceSubresource(w http.ResponseWriter, r *http.Request) {
	if !s.serviceManager.Available() {
		writeError(w, http.StatusNotImplemented, "systemd is not available on this host")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/services/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	unit := parts[0]
	resource := parts[1]

	switch resource {
	case "action":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		if !s.requireGroups(w, r, rebootGroups...) {
			return
		}
		var req struct {
			Action      string `json:"action"`
			ConfirmSelf string `json:"confirm_self"`
		}
		if !decodeJSONBody(w, r, 1<<20, &req) {
			return
		}
		if unit == "homeserver-ui.service" && (req.Action == "stop" || req.Action == "disable") && req.ConfirmSelf != unit {
			writeError(w, http.StatusBadRequest, "confirm_self must match homeserver-ui.service to stop/disable it")
			return
		}
		out, err := s.serviceManager.Action(unit, req.Action)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"success": false, "output": out, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "output": out})
	case "logs":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		lines := 100
		if raw := r.URL.Query().Get("n"); raw != "" {
			if _, err := fmt.Sscanf(raw, "%d", &lines); err != nil {
				lines = 100
			}
		}
		out, err := s.serviceManager.Logs(unit, lines)
		if err != nil {
			writeError(w, http.StatusBadRequest, strings.TrimSpace(out)+" "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, out)
	default:
		writeError(w, http.StatusNotFound, "Not found")
	}
}
