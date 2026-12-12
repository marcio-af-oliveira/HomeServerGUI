package packages

import (
	"context"
	"time"
)

// UpdateStatus is the cached result of the last background update check.
type UpdateStatus struct {
	Updates   []Package  `json:"updates"`
	Count     int        `json:"count"`
	CheckedAt *time.Time `json:"checked_at"` // nil until the first check finished
	Checking  bool       `json:"checking"`
	Error     string     `json:"error,omitempty"`
}

// Status returns the cached update status without running any package tool.
func (m *Manager) Status() UpdateStatus {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	s := m.status
	if s.Updates == nil {
		s.Updates = []Package{}
	}
	return s
}

// RefreshStatus recomputes the list of available updates. With updateIndex it
// first refreshes the repository lists (apt-get update and friends). A check
// that is already running is not started twice.
func (m *Manager) RefreshStatus(updateIndex bool) {
	m.statusMu.Lock()
	if m.status.Checking {
		m.statusMu.Unlock()
		return
	}
	m.status.Checking = true
	m.statusMu.Unlock()

	errMsg := ""
	if updateIndex {
		// dnf/yum "check-update" exits 100 when updates exist; that is not a failure.
		if res := m.Update(); !res.Success && m.detected.Name != "dnf" && m.detected.Name != "yum" {
			errMsg = "Refreshing the package lists failed: " + res.Error
		}
	}
	updates, err := m.CheckUpdates()
	if err != nil && errMsg == "" {
		errMsg = err.Error()
	}

	now := time.Now()
	m.statusMu.Lock()
	m.status = UpdateStatus{Updates: updates, Count: len(updates), CheckedAt: &now, Error: errMsg}
	m.statusMu.Unlock()
}

// StartAutoCheck keeps the update status fresh in the background. It reads the
// check interval before every cycle, so changes in the settings apply without
// a restart; an interval of zero or less pauses the refresh of the lists.
func (m *Manager) StartAutoCheck(ctx context.Context, interval func() time.Duration) {
	if !m.Available() {
		return
	}
	go func() {
		// Show what the current package index already knows right away, then
		// refresh the index shortly after start-up (keeps boot light on small boards).
		m.RefreshStatus(false)
		delay := 2 * time.Minute
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			iv := interval()
			if iv <= 0 {
				delay = 10 * time.Minute
				continue
			}
			m.RefreshStatus(true)
			delay = iv
		}
	}()
}
