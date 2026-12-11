package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrInvalidCredentials is returned when username or password is incorrect.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrAccountDisabled is returned when the account is locked or expired.
var ErrAccountDisabled = errors.New("account is disabled")

// ErrInsufficientPrivileges is returned when the user lacks sudo/root access.
var ErrInsufficientPrivileges = errors.New("insufficient privileges")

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

// Verifier authenticates users against /etc/shadow and checks sudo privileges.
type Verifier struct {
	shadowPath string
	passwdPath string
	groupPath  string
}

// NewVerifier creates a new shadow-based authenticator.
func NewVerifier() *Verifier {
	return &Verifier{
		shadowPath: "/etc/shadow",
		passwdPath: "/etc/passwd",
		groupPath:  "/etc/group",
	}
}

// Authenticate verifies a username/password combination against /etc/shadow.
// It also checks that the user has sudo/root privileges (UID 0 or in sudo group).
func (v *Verifier) Authenticate(username, password string) error {
	entry, err := v.getShadowEntry(username)
	if err != nil {
		return ErrInvalidCredentials
	}

	if entry.Password == "" || entry.Password == "!" || entry.Password == "*" {
		return ErrAccountDisabled
	}

	if !v.verifyPassword(password, entry.Password) {
		return ErrInvalidCredentials
	}

	if !v.hasSudoAccess(username) {
		return ErrInsufficientPrivileges
	}

	return nil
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

// verifyPassword checks a plaintext password against a crypt(3) hash.
// Supports MD5 ($1$), SHA-256 ($5$), and SHA-512 ($6$) crypt formats.
// Uses openssl passwd for hash computation.
func (v *Verifier) verifyPassword(password, hash string) bool {
	salt, rounds := v.extractSalt(hash)
	if salt == "" {
		return false
	}

	var cmd *exec.Cmd
	if strings.HasPrefix(hash, "$6$") {
		if rounds > 0 {
			cmd = exec.Command("openssl", "passwd", "-6", "-rounds", strconv.Itoa(rounds), "-salt", salt, password)
		} else {
			cmd = exec.Command("openssl", "passwd", "-6", "-salt", salt, password)
		}
	} else if strings.HasPrefix(hash, "$5$") {
		if rounds > 0 {
			cmd = exec.Command("openssl", "passwd", "-5", "-rounds", strconv.Itoa(rounds), "-salt", salt, password)
		} else {
			cmd = exec.Command("openssl", "passwd", "-5", "-salt", salt, password)
		}
	} else if strings.HasPrefix(hash, "$1$") {
		cmd = exec.Command("openssl", "passwd", "-1", "-salt", salt, password)
	} else {
		return false
	}

	output, err := cmd.Output()
	if err != nil {
		return false
	}

	computed := strings.TrimSpace(string(output))
	return subtleCompare(computed, hash)
}

// extractSalt parses the salt and optional rounds from a crypt(3) hash.
func (v *Verifier) extractSalt(hash string) (string, int) {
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

// hasSudoAccess checks if the user is root (UID 0) or a member of the sudo group.
func (v *Verifier) hasSudoAccess(username string) bool {
	u, err := user.Lookup(username)
	if err != nil {
		return false
	}

	uid, _ := strconv.Atoi(u.Uid)
	if uid == 0 {
		return true
	}

	sudoGroups := []string{"sudo", "wheel", "admin"}
	for _, g := range sudoGroups {
		if v.isUserInGroup(username, g) {
			return true
		}
	}

	return false
}

// isUserInGroup checks if a user is a member of a group (primary or supplementary).
func (v *Verifier) isUserInGroup(username, groupName string) bool {
	g, err := user.LookupGroup(groupName)
	if err != nil {
		return false
	}

	u, err := user.Lookup(username)
	if err == nil && u.Gid == g.Gid {
		return true
	}

	data, err := os.ReadFile(v.groupPath)
	if err != nil {
		return false
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		parts := strings.Split(line, ":")
		if len(parts) < 4 {
			continue
		}
		if parts[0] == groupName {
			members := strings.Split(parts[3], ",")
			for _, m := range members {
				if m == username {
					return true
				}
			}
		}
	}

	return false
}

// Session represents an authenticated user session.
type Session struct {
	TokenID   string    `json:"-"`
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	IsSudoer  bool      `json:"is_sudoer"`
}

// SessionManager manages user sessions in memory with thread safety.
type SessionManager struct {
	sessions map[string]*Session
	timeout  time.Duration
	mu       sync.Mutex
}

// NewSessionManager creates a new session manager.
func NewSessionManager(timeout time.Duration) *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*Session),
		timeout:  timeout,
	}
}

// Create creates a new session for the given username.
func (m *SessionManager) Create(username string, isSudoer bool) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	token, err := newSessionToken()
	if err != nil {
		// In practice this should never fail on Linux with a working kernel RNG.
		token = fmt.Sprintf("fallback-%s-%d", username, now.UnixNano())
	}

	sess := &Session{
		TokenID:   token,
		Username:  username,
		ExpiresAt: now.Add(m.timeout),
		CreatedAt: now,
		IsSudoer:  isSudoer,
	}
	m.sessions[sess.Token()] = sess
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