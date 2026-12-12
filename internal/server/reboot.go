package server

import (
	"log"
	"net/http"
	"os/exec"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/packages"
)

// rebootGroups may reboot the machine besides the root group: sudo/wheel
// members can already run `sudo reboot` from a shell.
var rebootGroups = []string{"sudo", "wheel"}

// handleRebootStatus reports whether installed updates need a reboot. It is
// readable by every signed-in user, so everybody sees the notice.
func (s *Server) handleRebootStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, packages.RebootRequired())
}

// handleReboot restarts the machine. The response is sent first; the reboot
// is started a moment later so the browser still receives it.
func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	bin, args := "", []string{}
	if p, err := exec.LookPath("systemctl"); err == nil {
		bin, args = p, []string{"reboot"}
	} else if p, err := exec.LookPath("reboot"); err == nil {
		bin = p
	} else {
		writeError(w, http.StatusInternalServerError, "Neither systemctl nor reboot is available on this system")
		return
	}

	user := sessionFrom(r).Username
	log.Printf("system: reboot requested by %s from %s", user, s.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})

	go func() {
		time.Sleep(1500 * time.Millisecond)
		if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
			log.Printf("system: reboot failed: %v: %s", err, out)
		}
	}()
}

// handleShutdown powers the machine off. The response is sent first; the
// shutdown is started a moment later so the browser still receives it.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	bin, args := "", []string{}
	if p, err := exec.LookPath("systemctl"); err == nil {
		bin, args = p, []string{"poweroff"}
	} else if p, err := exec.LookPath("shutdown"); err == nil {
		bin, args = p, []string{"-h", "now"}
	} else {
		writeError(w, http.StatusInternalServerError, "Neither systemctl nor shutdown is available on this system")
		return
	}

	user := sessionFrom(r).Username
	log.Printf("system: shutdown requested by %s from %s", user, s.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"status":  "shutting_down",
	})

	go func() {
		time.Sleep(1500 * time.Millisecond)
		if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
			log.Printf("system: shutdown failed: %v: %s", err, out)
		}
	}()
}
