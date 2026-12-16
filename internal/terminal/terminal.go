// Package terminal manages interactive shell sessions on pseudo-terminals,
// each running with the permissions of the signed-in Linux user.
package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"sync"
)

// Default terminal size when the client does not report one.
const (
	DefaultCols = 80
	DefaultRows = 24
)

// Account describes the Linux account a shell session runs as.
type Account struct {
	Username string
	UID      uint32
	GID      uint32
	Groups   []uint32
	Home     string
	Shell    string
}

// Session is one interactive shell attached to a PTY.
type Session struct {
	ID     string
	Owner  string // username of the session that opened it
	master *os.File
	cmd    *exec.Cmd

	mu     sync.Mutex
	closed bool
}

// Manager keeps track of live terminal sessions.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
}

// NewManager creates an empty session manager.
func NewManager() *Manager {
	return &Manager{sessions: make(map[string]*Session)}
}

// Create spawns a shell on a new PTY running as the given account.
func (m *Manager) Create(owner string, acct Account, cols, rows uint16) (*Session, error) {
	if cols == 0 {
		cols = DefaultCols
	}
	if rows == 0 {
		rows = DefaultRows
	}
	if acct.Shell == "" {
		acct.Shell = ShellForUser(acct.Username)
	}
	if acct.Home == "" {
		acct.Home = "/"
	}

	master, slave, err := openPTY(cols, rows)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(acct.Shell)
	cmd.Dir = acct.Home
	cmd.Env = []string{
		"HOME=" + acct.Home,
		"USER=" + acct.Username,
		"LOGNAME=" + acct.Username,
		"SHELL=" + acct.Shell,
		"TERM=xterm-256color",
		"LANG=C.UTF-8",
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
	}
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	// Stdin is the PTY slave and will be fd 0 in the child, which is the
	// controlling terminal number SysProcAttr expects.
	cmd.SysProcAttr = processAttr(acct, 0)

	if err := cmd.Start(); err != nil {
		slave.Close()
		master.Close()
		return nil, fmt.Errorf("start shell %s: %w", acct.Shell, err)
	}
	// The child holds its own copies of the slave fds.
	slave.Close()

	id, err := newID()
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		master.Close()
		return nil, err
	}

	sess := &Session{ID: id, Owner: owner, master: master, cmd: cmd}
	m.mu.Lock()
	m.sessions[id] = sess
	m.mu.Unlock()
	return sess, nil
}

// Get returns the session with the given ID, but only if it belongs to owner.
func (m *Manager) Get(id, owner string) *Session {
	if id == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sess := m.sessions[id]
	if sess == nil || sess.Owner != owner {
		return nil
	}
	return sess
}

// Remove closes and forgets a session.
func (m *Manager) Remove(id string) {
	m.mu.Lock()
	sess := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

// CloseAll terminates every session (used on server shutdown).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for id, sess := range m.sessions {
		sessions = append(sessions, sess)
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	for _, sess := range sessions {
		sess.Close()
	}
}

// Read reads raw output from the shell's PTY. It blocks until data is
// available, the terminal is closed, or the shell exits.
func (s *Session) Read(p []byte) (int, error) {
	return s.master.Read(p)
}

// Write sends raw input (keystrokes) to the shell.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, fmt.Errorf("terminal session closed")
	}
	return s.master.Write(p)
}

// Resize changes the PTY window size.
func (s *Session) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return fmt.Errorf("invalid terminal size")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("terminal session closed")
	}
	return setWindowSize(int(s.master.Fd()), cols, rows)
}

// Close kills the shell and releases the PTY. Safe to call twice.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()

	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_, _ = s.cmd.Process.Wait()
	}
	if s.master != nil {
		_ = s.master.Close()
	}
}

// ShellForUser returns the login shell for username from /etc/passwd,
// falling back to /bin/sh when it cannot be determined.
func ShellForUser(username string) string {
	shell := shellFromPasswd("/etc/passwd", username)
	if shell == "" {
		return "/bin/sh"
	}
	return shell
}

func shellFromPasswd(path, username string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) >= 7 && fields[0] == username {
			return fields[6]
		}
	}
	return ""
}

func newID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// AccountForUser builds an Account from the system user database.
func AccountForUser(username string) (Account, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return Account{}, err
	}
	uid, err := parseUint32(u.Uid)
	if err != nil {
		return Account{}, err
	}
	gid, err := parseUint32(u.Gid)
	if err != nil {
		return Account{}, err
	}
	acct := Account{
		Username: u.Username,
		UID:      uid,
		GID:      gid,
		Groups:   []uint32{gid},
		Home:     u.HomeDir,
	}
	if ids, err := u.GroupIds(); err == nil {
		for _, id := range ids {
			if g, err := parseUint32(id); err == nil && g != gid {
				acct.Groups = append(acct.Groups, g)
			}
		}
	}
	return acct, nil
}

func parseUint32(s string) (uint32, error) {
	if s == "" {
		return 0, fmt.Errorf("not a number: %q", s)
	}
	var n uint64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number: %q", s)
		}
		n = n*10 + uint64(c-'0')
		if n > 0xFFFFFFFF {
			return 0, fmt.Errorf("number out of range: %q", s)
		}
	}
	return uint32(n), nil
}
