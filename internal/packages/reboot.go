package packages

import (
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// RebootStatus tells whether installed updates need a restart of the machine.
type RebootStatus struct {
	Required bool `json:"required"`
	// Packages that asked for the reboot (Debian/Ubuntu only).
	Packages []string `json:"packages"`
}

var rebootFlagFiles = []string{"/run/reboot-required", "/var/run/reboot-required"}

var rebootCache struct {
	sync.Mutex
	at     time.Time
	status RebootStatus
}

// RebootRequired reports whether a reboot is pending. Debian-based systems
// leave a flag file behind when a package such as the kernel asks for it;
// dnf/yum systems are asked through `needs-restarting -r`. The answer is
// cached briefly because the UI polls it.
func RebootRequired() RebootStatus {
	rebootCache.Lock()
	defer rebootCache.Unlock()
	if time.Since(rebootCache.at) < 20*time.Second {
		return rebootCache.status
	}

	st := RebootStatus{Packages: []string{}}
	for _, flag := range rebootFlagFiles {
		if _, err := os.Stat(flag); err != nil {
			continue
		}
		st.Required = true
		if raw, err := os.ReadFile(flag + ".pkgs"); err == nil {
			seen := map[string]bool{}
			for _, name := range strings.Fields(string(raw)) {
				if !seen[name] {
					seen[name] = true
					st.Packages = append(st.Packages, name)
				}
			}
			sort.Strings(st.Packages)
		}
		break
	}

	if !st.Required {
		if path, err := exec.LookPath("needs-restarting"); err == nil {
			// Exit status 1 means "reboot required"; 0 means not required.
			if _, err := run(30*time.Second, path, "-r"); err != nil {
				if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
					st.Required = true
				}
			}
		}
	}

	rebootCache.at = time.Now()
	rebootCache.status = st
	return st
}

// InvalidateRebootCache makes the next RebootRequired call look again, e.g.
// right after an upgrade.
func InvalidateRebootCache() {
	rebootCache.Lock()
	rebootCache.at = time.Time{}
	rebootCache.Unlock()
}
