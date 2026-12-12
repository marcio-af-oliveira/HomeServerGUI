// Package services manages systemd services through the systemctl and
// journalctl command-line tools. Only the standard library is used, nothing is
// ever run through a shell, and every value that reaches a command line is
// validated first.
package services

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SelfUnit is the unit this program runs as (see build/install.sh). It must
// not be stopped or disabled from its own UI, and restarting it is handled
// specially because the restart ends the request that asked for it.
const SelfUnit = "homeserver-ui.service"

const (
	queryTimeout  = 20 * time.Second
	actionTimeout = 90 * time.Second

	// MaxLogLines is the most journal lines a single request may ask for.
	MaxLogLines = 500
	// DefaultLogLines is used when the caller does not say.
	DefaultLogLines = 100
)

// Error kinds, mapped to HTTP statuses by the server.
const (
	KindInvalid     = "invalid"
	KindNotFound    = "notfound"
	KindProtected   = "protected"
	KindUnavailable = "unavailable"
	KindFailed      = "failed"
)

// Error is a failure with a coarse category and a message that is safe to show
// to the user (for systemctl failures it is systemctl's own stderr).
type Error struct {
	Kind    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func invalid(format string, args ...interface{}) *Error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

// Service describes one systemd service unit.
type Service struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	LoadState     string `json:"load_state"`
	ActiveState   string `json:"active_state"`
	SubState      string `json:"sub_state"`
	UnitFileState string `json:"unit_file_state"`
	// Enabled is true when the unit starts at boot.
	Enabled bool `json:"enabled"`
	// CanToggleAutoboot is true only for "enabled" and "disabled" units.
	// Static, masked, indirect, generated and alias units cannot be toggled.
	CanToggleAutoboot bool `json:"can_toggle_autoboot"`
	// Protected units cannot be stopped or disabled from this UI.
	Protected bool `json:"protected"`
}

// Result is the outcome of an action.
type Result struct {
	Service *Service
	// Restarting is true when the action restarts this very program: the
	// restart happens a moment after the response was sent.
	Restarting bool
}

var (
	// unitName is the only shape of unit name that is ever passed to a command.
	unitName   = regexp.MustCompile(`^[a-zA-Z0-9@._:-]+\.service$`)
	unitsLine  = regexp.MustCompile(`^(\S+\.service)\s+(\S+)\s+(\S+)\s+(\S+)\s*(.*)$`)
	allowedAct = map[string]bool{"start": true, "stop": true, "restart": true, "enable": true, "disable": true}
)

// ValidateName checks a unit name. Besides the pattern it refuses a leading
// hyphen (it would be read as an option), "..", and any path separator.
func ValidateName(name string) error {
	switch {
	case name == "" || len(name) > 256:
		return invalid("invalid service name")
	case strings.HasPrefix(name, "-"):
		return invalid("a service name cannot start with '-'")
	case strings.Contains(name, ".."), strings.ContainsAny(name, "/\\"):
		return invalid("a service name cannot contain path components")
	case !unitName.MatchString(name):
		return invalid("invalid service name %q: expected letters, digits and @ . _ : - ending in .service", name)
	}
	return nil
}

// ValidateAction checks an action against the allowlist.
func ValidateAction(action string) error {
	if !allowedAct[action] {
		return invalid("unknown action %q: allowed are start, stop, restart, enable, disable", action)
	}
	return nil
}

// IsSelf reports whether the unit is this program's own service.
func IsSelf(name string) bool { return name == SelfUnit }

// Manager talks to systemd.
type Manager struct{}

// NewManager creates a Manager.
func NewManager() *Manager { return &Manager{} }

// Available reports whether systemd is the init system of this host. When it
// is not, the reason says why.
func (m *Manager) Available() (bool, string) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false, "systemctl was not found: this host does not use systemd."
	}
	if st, err := os.Stat("/run/systemd/system"); err != nil || !st.IsDir() {
		return false, "systemd is installed but is not running as the init system of this host (for example inside a container)."
	}
	return true, ""
}

func (m *Manager) requireAvailable() error {
	if ok, reason := m.Available(); !ok {
		return &Error{Kind: KindUnavailable, Message: reason}
	}
	return nil
}

// run executes a command without a shell, with a deadline and a locale-neutral,
// colourless, pager-less environment.
func run(timeout time.Duration, name string, args ...string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "SYSTEMD_COLORS=0", "SYSTEMD_PAGER=", "SYSTEMD_URLIFY=0")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s", timeout)
	}
	return out.String(), strings.TrimSpace(errb.String()), err
}

func failure(stderr string, err error) *Error {
	msg := stderr
	if msg == "" {
		msg = err.Error()
	}
	return &Error{Kind: KindFailed, Message: msg}
}

// List returns every service unit: those with a unit file on disk and those
// that are loaded (which includes instances such as getty@tty1.service).
func (m *Manager) List() ([]Service, error) {
	if err := m.requireAvailable(); err != nil {
		return nil, err
	}

	files, stderr, err := run(queryTimeout, "systemctl", "list-unit-files", "--type=service", "--no-pager", "--no-legend")
	if err != nil && files == "" {
		return nil, failure(stderr, err)
	}
	units, stderr, err := run(queryTimeout, "systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend", "--plain")
	if err != nil && units == "" {
		return nil, failure(stderr, err)
	}

	return merge(parseUnitFiles(files), parseUnits(units)), nil
}

// parseUnitFiles reads `systemctl list-unit-files` into name -> file state.
func parseUnitFiles(out string) map[string]string {
	states := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && strings.HasSuffix(f[0], ".service") {
			states[f[0]] = f[1]
		}
	}
	return states
}

// parseUnits reads `systemctl list-units --plain` (UNIT LOAD ACTIVE SUB DESCRIPTION).
func parseUnits(out string) []Service {
	var list []Service
	for _, line := range strings.Split(out, "\n") {
		// Older systemd versions put a status bullet in front of problem units.
		line = strings.TrimLeft(line, " \t●*×○")
		m := unitsLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		list = append(list, Service{
			Name:        m[1],
			LoadState:   m[2],
			ActiveState: m[3],
			SubState:    m[4],
			Description: strings.TrimSpace(m[5]),
		})
	}
	return list
}

// merge combines both views. Units that exist only as files are reported as
// not loaded and inactive. Names that could never be passed to an action
// (for example those with escaped "\x2d" characters) are left out.
func merge(fileStates map[string]string, loaded []Service) []Service {
	byName := make(map[string]*Service, len(fileStates)+len(loaded))

	for name, state := range fileStates {
		byName[name] = &Service{
			Name: name, LoadState: "not-loaded", ActiveState: "inactive", SubState: "dead",
			UnitFileState: state,
		}
	}
	for i := range loaded {
		l := loaded[i]
		if s, ok := byName[l.Name]; ok {
			s.LoadState, s.ActiveState, s.SubState, s.Description = l.LoadState, l.ActiveState, l.SubState, l.Description
		} else {
			byName[l.Name] = &l
		}
	}

	out := make([]Service, 0, len(byName))
	for _, s := range byName {
		if ValidateName(s.Name) != nil {
			continue
		}
		finish(s)
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// finish fills the fields derived from the others.
func finish(s *Service) {
	if strings.HasPrefix(s.UnitFileState, "masked") && s.LoadState == "not-loaded" {
		s.LoadState = "masked"
	}
	s.Enabled = s.UnitFileState == "enabled" || s.UnitFileState == "enabled-runtime"
	s.CanToggleAutoboot = s.UnitFileState == "enabled" || s.UnitFileState == "disabled"
	s.Protected = IsSelf(s.Name)
}

// Get returns the current state of one service.
func (m *Manager) Get(name string) (*Service, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	if err := m.requireAvailable(); err != nil {
		return nil, err
	}

	out, stderr, err := run(queryTimeout, "systemctl", "show", "--no-pager",
		"-p", "Id", "-p", "Description", "-p", "LoadState", "-p", "ActiveState",
		"-p", "SubState", "-p", "UnitFileState", name)
	if err != nil {
		return nil, failure(stderr, err)
	}

	props := parseShow(out)
	if props["LoadState"] == "not-found" {
		return nil, &Error{Kind: KindNotFound, Message: fmt.Sprintf("service %s was not found", name)}
	}
	s := &Service{
		Name:          name,
		Description:   props["Description"],
		LoadState:     props["LoadState"],
		ActiveState:   props["ActiveState"],
		SubState:      props["SubState"],
		UnitFileState: props["UnitFileState"],
	}
	finish(s)
	return s, nil
}

// parseShow reads the Key=Value output of `systemctl show`.
func parseShow(out string) map[string]string {
	props := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			props[k] = v
		}
	}
	return props
}

// Perform runs start, stop, restart, enable or disable on a service and returns
// its state afterwards. The command is `systemctl <action> <unit>` with the
// arguments passed as separate values, never through a shell.
func (m *Manager) Perform(name, action string) (*Result, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	if err := ValidateAction(action); err != nil {
		return nil, err
	}
	if err := m.requireAvailable(); err != nil {
		return nil, err
	}

	if IsSelf(name) && (action == "stop" || action == "disable") {
		return nil, &Error{Kind: KindProtected, Message: "HomeServerUI cannot " + action + " itself: you would lose access to this page. Use a terminal on the server if you really need to."}
	}
	if strings.HasSuffix(name, "@.service") && (action == "start" || action == "stop" || action == "restart") {
		return nil, invalid("%s is a template; start an instance such as %s instead", name, strings.Replace(name, "@.", "@name.", 1))
	}

	current, err := m.Get(name)
	if err != nil {
		return nil, err
	}

	if IsSelf(name) && action == "restart" {
		// Restarting ourselves kills the process that is answering this
		// request, so reply first and queue the restart a moment later.
		go func() {
			time.Sleep(1500 * time.Millisecond)
			run(queryTimeout, "systemctl", "--no-ask-password", "--no-block", "restart", name)
		}()
		return &Result{Service: current, Restarting: true}, nil
	}

	if _, stderr, err := run(actionTimeout, "systemctl", "--no-ask-password", action, name); err != nil {
		return nil, failure(stderr, err)
	}

	updated, err := m.Get(name)
	if err != nil {
		return nil, err
	}
	return &Result{Service: updated}, nil
}

// Logs returns the last lines of a service's journal.
func (m *Manager) Logs(name string, lines int) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if err := m.requireAvailable(); err != nil {
		return "", err
	}
	if _, err := exec.LookPath("journalctl"); err != nil {
		return "", &Error{Kind: KindUnavailable, Message: "journalctl was not found on this host."}
	}
	if lines <= 0 {
		lines = DefaultLogLines
	}
	if lines > MaxLogLines {
		lines = MaxLogLines
	}

	out, stderr, err := run(queryTimeout, "journalctl", "-u", name, "-n", fmt.Sprint(lines), "--no-pager", "-o", "short-iso")
	if err != nil {
		return "", failure(stderr, err)
	}
	if strings.TrimSpace(out) == "" && stderr != "" {
		return stderr, nil
	}
	return out, nil
}
