package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/packages"
)

var percentRe = regexp.MustCompile(`\b(\d{1,3})%\b`)

func (s *Server) wantsPackageStream(r *http.Request) bool {
	if r.URL.Query().Get("stream") == "1" {
		return true
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/event-stream")
}

func setSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
}

func writeSSEComment(w http.ResponseWriter, flusher http.Flusher, comment string) bool {
	if _, err := fmt.Fprintf(w, ": %s\n\n", comment); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, event string, payload interface{}) bool {
	data, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "event: %s\n", event); err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

func progressFromLine(line string) (int, bool) {
	m := percentRe.FindStringSubmatch(line)
	if len(m) != 2 {
		return 0, false
	}
	var p int
	_, _ = fmt.Sscanf(m[1], "%d", &p)
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return p, true
}

func (s *Server) streamPackageCommand(w http.ResponseWriter, flusher http.Flusher, stage string, step, total int, command []string) (int, error) {
	var writeMu sync.Mutex
	writeEvent := func(event string, payload interface{}) bool {
		writeMu.Lock()
		defer writeMu.Unlock()
		return writeSSEEvent(w, flusher, event, payload)
	}
	writeComment := func(comment string) bool {
		writeMu.Lock()
		defer writeMu.Unlock()
		return writeSSEComment(w, flusher, comment)
	}

	_ = writeEvent("status", map[string]interface{}{
		"stage":   stage,
		"label":   stage,
		"running": true,
	})
	_ = writeEvent("progress", map[string]interface{}{
		"stage": stage,
		"step":  step,
		"total": total,
	})

	stopKeepAlive := make(chan struct{})
	defer close(stopKeepAlive)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopKeepAlive:
				return
			case <-ticker.C:
				_ = writeComment("keepalive")
			}
		}
	}()

	exitCode, err := s.pkgManager.StreamCommand(45*time.Minute, command, func(line string, isStderr bool) {
		streamName := "stdout"
		if isStderr {
			streamName = "stderr"
		}
		_ = writeEvent("line", map[string]interface{}{
			"stage":  stage,
			"stream": streamName,
			"text":   line,
		})
		if pct, ok := progressFromLine(line); ok {
			_ = writeEvent("progress", map[string]interface{}{
				"stage":   stage,
				"step":    step,
				"total":   total,
				"percent": pct,
			})
		}
	})
	if err == nil {
		_ = writeEvent("progress", map[string]interface{}{
			"stage":   stage,
			"step":    step,
			"total":   total,
			"percent": 100,
		})
	}
	return exitCode, err
}

func (s *Server) finishPackageStream(w http.ResponseWriter, flusher http.Flusher, success bool, exitCode int, err error) {
	s.pkgManager.RefreshStatus(false)
	st := s.pkgManager.Status()

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	_ = writeSSEEvent(w, flusher, "done", map[string]interface{}{
		"success":                 success,
		"exit_code":               exitCode,
		"error":                   errMsg,
		"updates_available_count": st.Count,
	})
}

func (s *Server) handlePackagesUpdateStream(w http.ResponseWriter) {
	setSSEHeaders(w)
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	command, err := s.pkgManager.BuildUpdateCommand()
	if err != nil {
		s.finishPackageStream(w, flusher, false, -1, err)
		return
	}

	exitCode, runErr := s.streamPackageCommand(w, flusher, "refresh-index", 1, 1, command)
	s.finishPackageStream(w, flusher, runErr == nil, exitCode, runErr)
}

func (s *Server) handlePackagesUpgradeStream(w http.ResponseWriter, req packageUpgradeRequest) {
	setSSEHeaders(w)
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	totalSteps := 1
	if req.Refresh && len(req.Packages) == 0 {
		totalSteps = 2
	}
	step := 1

	if totalSteps == 2 {
		command, err := s.pkgManager.BuildUpdateCommand()
		if err != nil {
			s.finishPackageStream(w, flusher, false, -1, err)
			return
		}
		exitCode, runErr := s.streamPackageCommand(w, flusher, "refresh-index", step, totalSteps, command)
		if runErr != nil {
			s.finishPackageStream(w, flusher, false, exitCode, fmt.Errorf("refreshing the package lists failed: %w", runErr))
			return
		}
		step++
	}

	upgradeCmd, err := s.pkgManager.BuildUpgradeCommand(req.Packages)
	if err != nil {
		s.finishPackageStream(w, flusher, false, -1, err)
		return
	}
	exitCode, runErr := s.streamPackageCommand(w, flusher, "upgrade", step, totalSteps, upgradeCmd)
	if runErr == nil {
		packages.InvalidateRebootCache()
	}
	s.finishPackageStream(w, flusher, runErr == nil, exitCode, runErr)
}
