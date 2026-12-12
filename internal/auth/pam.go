package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/user"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// validUsername matches POSIX-portable login names (as accepted by useradd).
var validUsername = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}\$?$`)

// maxPasswordLen bounds the password size handed to the verifier.
const maxPasswordLen = 1024

// helperPaths are the usual locations of the PAM unix_chkpwd helper.
var helperPaths = []string{
	"/usr/sbin/unix_chkpwd",
	"/sbin/unix_chkpwd",
	"/usr/bin/unix_chkpwd",
	"/bin/unix_chkpwd",
	"/usr/lib/unix_chkpwd",
}

// ErrInvalidCredentials is returned when username or password is incorrect.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrAccountDisabled is returned when the account is locked or expired.
var ErrAccountDisabled = errors.New("account is disabled")

// shadowEntry represents a line from /etc/shadow.
type shadowEntry struct {
	Username string
	Password string
	LastChg  string
	Min      string
	Max      string
	Warn     string
	Inact    string
	Expire   string
	Reserved string
}

// Verifier authenticates Linux accounts against /etc/shadow.
type Verifier struct {
	shadowPath string
	groupPath  string
}

// NewVerifier creates a new shadow-based authenticator.
func NewVerifier() *Verifier {
	return &Verifier{
		shadowPath: "/etc/shadow",
		groupPath:  "/etc/group",
	}
}

// Identity describes the verified account.
type Identity struct {
	Username string
	UID      int
	Home     string
}

// AccountValid reports whether the account still exists with the same UID, so
// a session cannot outlive a deleted or recreated account.
func (v *Verifier) AccountValid(username string, uid int) bool {
	u, err := user.Lookup(username)
	if err != nil {
		return false
	}
	current, err := strconv.Atoi(u.Uid)
	return err == nil && current == uid
}

// InRootGroup reports whether the account exists and belongs to the root group
// (GID 0), either as its primary group or as a listed member in /etc/group.
// It reads the files on every call, so changes take effect immediately.
func (v *Verifier) InRootGroup(username string) bool {
	return v.memberOf(username, func(_, gid string) bool { return gid == "0" })
}

// InGroup reports whether the account belongs to the named group (primary or
// supplementary). A group that does not exist never matches.
func (v *Verifier) InGroup(username, group string) bool {
	return v.memberOf(username, func(name, _ string) bool { return name == group })
}

// IsPrivilegedUser reports whether a user is allowed to perform administrative
// actions in the UI: UID 0 or membership of root/sudo/wheel.
func (v *Verifier) IsPrivilegedUser(username string) bool {
	u, err := user.Lookup(username)
	if err != nil {
		return false
	}
	if uid, err := strconv.Atoi(u.Uid); err == nil && uid == 0 {
		return true
	}
	return v.memberOf(username, func(name, gid string) bool {
		return gid == "0" || name == "root" || name == "sudo" || name == "wheel"
	})
}

func (v *Verifier) memberOf(username string, match func(name, gid string) bool) bool {
	u, err := user.Lookup(username)
	if err != nil {
		return false
	}

	// Primary group can satisfy the match even if supplemental group lookup fails.
	if g, err := user.LookupGroupId(u.Gid); err == nil && match(g.Name, g.Gid) {
		return true
	}

	groupIDs, err := u.GroupIds()
	if err != nil {
		groupIDs = nil
	}
	for _, gid := range groupIDs {
		g, err := user.LookupGroupId(gid)
		if err != nil {
			continue
		}
		if match(g.Name, g.Gid) {
			return true
		}
	}

	// Fallback for environments where GroupIds cannot resolve all memberships.
	data, err := os.ReadFile(v.groupPath)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, ":")
		if len(parts) < 3 || !match(parts[0], parts[2]) {
			continue
		}
		if u.Gid == parts[2] {
			return true
		}
		if len(parts) >= 4 {
			for _, member := range strings.Split(parts[3], ",") {
				if strings.TrimSpace(member) == u.Username {
					return true
				}
			}
		}
	}
	return false
}

// Authenticate verifies a username/password combination against the host's
// Linux account database. Any account with a usable password may sign in; what
// it can then do is decided by the operating system, because file operations
// run as that account.
func (v *Verifier) Authenticate(username, password string) (*Identity, error) {
	if !validUsername.MatchString(username) || password == "" ||
		len(password) > maxPasswordLen || strings.ContainsRune(password, 0) {
		return nil, ErrInvalidCredentials
	}

	u, err := user.Lookup(username)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	entry, err := v.getShadowEntry(u.Username)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	if entry.Password == "" || strings.HasPrefix(entry.Password, "!") || strings.HasPrefix(entry.Password, "*") {
		return nil, ErrAccountDisabled
	}
	if accountExpired(entry) {
		return nil, ErrAccountDisabled
	}

	if !v.verifyPassword(u.Username, password, entry.Password) {
		return nil, ErrInvalidCredentials
	}

	uid, _ := strconv.Atoi(u.Uid)
	return &Identity{Username: u.Username, UID: uid, Home: u.HomeDir}, nil
}

// accountExpired reports whether the shadow account-expiry date has passed.
func accountExpired(e *shadowEntry) bool {
	if e.Expire == "" {
		return false
	}
	days, err := strconv.ParseInt(e.Expire, 10, 64)
	if err != nil || days < 0 {
		return false
	}
	return time.Now().Unix()/86400 >= days
}

// getShadowEntry reads the shadow entry for the given username.
func (v *Verifier) getShadowEntry(username string) (*shadowEntry, error) {
	data, err := os.ReadFile(v.shadowPath)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		parts := strings.Split(line, ":")
		if len(parts) < 2 {
			continue
		}
		if parts[0] == username {
			for len(parts) < 9 {
				parts = append(parts, "")
			}
			return &shadowEntry{
				Username: parts[0],
				Password: parts[1],
				LastChg:  parts[2],
				Min:      parts[3],
				Max:      parts[4],
				Warn:     parts[5],
				Inact:    parts[6],
				Expire:   parts[7],
				Reserved: parts[8],
			}, nil
		}
	}

	return nil, fmt.Errorf("user %s not found in shadow", username)
}

// verifyPassword checks a plaintext password for a user. It prefers the PAM
// unix_chkpwd helper (handles every hash type the system supports, including
// yescrypt, the default on Debian 12 / Raspberry Pi OS Bookworm) and falls
// back to openssl for the older MD5/SHA-256/SHA-512 crypt formats.
// The password is only ever passed over stdin, never on a command line.
func (v *Verifier) verifyPassword(username, password, hash string) bool {
	if helper := findHelper(); helper != "" {
		return runHelper(helper, username, password)
	}
	return verifyWithOpenSSL(password, hash)
}

func findHelper() string {
	for _, p := range helperPaths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// runHelper invokes `unix_chkpwd <user> nonull` with the NUL-terminated
// password on stdin. Exit status 0 means the password is correct.
func runHelper(helper, username, password string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, helper, username, "nonull")
	cmd.Stdin = bytes.NewReader(append([]byte(password), 0))
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// 1 and 7 (PAM_AUTH_ERR) are the normal "wrong password" results.
		if code := exitErr.ExitCode(); code != 1 && code != 7 {
			log.Printf("auth: %s exited with status %d: %s", helper, code, strings.TrimSpace(stderr.String()))
		}
		return false
	}
	log.Printf("auth: could not run %s: %v", helper, err)
	return false
}

// verifyWithOpenSSL is the fallback when unix_chkpwd is unavailable. It cannot
// verify yescrypt ($y$) hashes.
func verifyWithOpenSSL(password, hash string) bool {
	salt, rounds := extractSalt(hash)
	if salt == "" {
		return false
	}

	var flag string
	switch {
	case strings.HasPrefix(hash, "$6$"):
		flag = "-6"
	case strings.HasPrefix(hash, "$5$"):
		flag = "-5"
	case strings.HasPrefix(hash, "$1$"):
		flag = "-1"
	default:
		log.Printf("auth: unsupported password hash type and no unix_chkpwd helper installed")
		return false
	}
	if rounds > 0 {
		salt = "rounds=" + strconv.Itoa(rounds) + "$" + salt
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "openssl", "passwd", flag, "-salt", salt, "-stdin")
	cmd.Stdin = strings.NewReader(password + "\n")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return subtleCompare(strings.TrimSpace(string(output)), hash)
}

// extractSalt parses the salt and optional rounds from a crypt(3) hash.
func extractSalt(hash string) (string, int) {
	parts := strings.Split(hash, "$")
	if len(parts) < 3 {
		return "", 0
	}

	rounds := 0
	var saltStart int

	if len(parts) == 4 {
		saltStart = 2
	} else if len(parts) == 5 && strings.HasPrefix(parts[2], "rounds=") {
		r, err := strconv.Atoi(strings.TrimPrefix(parts[2], "rounds="))
		if err != nil {
			return "", 0
		}
		rounds = r
		saltStart = 3
	} else {
		return "", 0
	}

	salt := parts[saltStart]
	if len(salt) > 16 {
		salt = salt[:16]
	}

	return salt, rounds
}

// subtleCompare performs a constant-time comparison of two strings.
func subtleCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// Session represents an authenticated user session.
type Session struct {
	TokenID   string    `json:"-"`
	Username  string    `json:"username"`
	UID       int       `json:"uid"`
	Home      string    `json:"home"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// SessionManager manages user sessions in memory with thread safety.
type SessionManager struct {
	sessions map[string]*Session
	timeout  time.Duration
	mu       sync.Mutex
}

// NewSessionManager creates a new session manager. A non-positive timeout
// falls back to 24 hours so sessions never expire instantly.
func NewSessionManager(timeout time.Duration) *SessionManager {
	if timeout <= 0 {
		timeout = 24 * time.Hour
	}
	return &SessionManager{
		sessions: make(map[string]*Session),
		timeout:  timeout,
	}
}

// Create creates a new session for a verified identity. It returns nil if a
// secure token cannot be generated.
func (m *SessionManager) Create(id *Identity) *Session {
	token, err := newSessionToken()
	if err != nil {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for t, s := range m.sessions {
		if now.After(s.ExpiresAt) {
			delete(m.sessions, t)
		}
	}

	sess := &Session{
		TokenID:   token,
		Username:  id.Username,
		UID:       id.UID,
		Home:      id.Home,
		ExpiresAt: now.Add(m.timeout),
		CreatedAt: now,
	}
	m.sessions[token] = sess
	return sess
}

// Get retrieves a session by token, returning nil if not found or expired.
func (m *SessionManager) Get(token string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	sess, ok := m.sessions[token]
	if !ok {
		return nil
	}

	if time.Now().After(sess.ExpiresAt) {
		delete(m.sessions, token)
		return nil
	}

	sess.ExpiresAt = time.Now().Add(m.timeout)
	return sess
}

// Remove deletes a session by token.
func (m *SessionManager) Remove(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, token)
}

// Token returns a unique session token based on username and creation time.
func (s *Session) Token() string {
	return s.TokenID
}

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}