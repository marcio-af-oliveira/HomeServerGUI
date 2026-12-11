package users

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// User represents a local UNIX account.
type User struct {
	Username string `json:"username"`
	UID      int    `json:"uid"`
	GID      int    `json:"gid"`
	HomeDir  string `json:"home_dir"`
	Shell    string `json:"shell"`
	System   bool   `json:"system"`
}

// Group represents a local UNIX group.
type Group struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
}

// Manager handles system user/group operations.
type Manager struct{}

var validName = regexp.MustCompile(`^[a-z_][a-z0-9_-]*[$]?$`)

// NewManager creates a user manager.
func NewManager() *Manager {
	return &Manager{}
}

// ListUsers parses /etc/passwd into API records.
func (m *Manager) ListUsers(includeSystem bool) ([]User, error) {
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return nil, err
	}

	var out []User
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 7 {
			continue
		}
		uid, _ := strconv.Atoi(parts[2])
		gid, _ := strconv.Atoi(parts[3])
		system := uid < 1000 && uid != 0
		if !includeSystem && system {
			continue
		}

		out = append(out, User{
			Username: parts[0],
			UID:      uid,
			GID:      gid,
			HomeDir:  parts[5],
			Shell:    parts[6],
			System:   system,
		})
	}

	return out, nil
}

// CreateUser creates a new local user.
func (m *Manager) CreateUser(username, password, shell, homeDir string, groups []string) error {
	if !validName.MatchString(username) {
		return fmt.Errorf("invalid username")
	}

	args := []string{username}
	if shell != "" {
		args = append([]string{"-s", shell}, args...)
	}
	if homeDir != "" {
		args = append([]string{"-d", homeDir, "-m"}, args...)
	}
	if len(groups) > 0 {
		args = append([]string{"-G", strings.Join(groups, ",")}, args...)
	}
	if err := exec.Command("useradd", args...).Run(); err != nil {
		return err
	}

	if password != "" {
		return m.SetPassword(username, password)
	}
	return nil
}

// DeleteUser removes a local user.
func (m *Manager) DeleteUser(username string, removeHome bool) error {
	if !validName.MatchString(username) {
		return fmt.Errorf("invalid username")
	}
	args := []string{}
	if removeHome {
		args = append(args, "-r")
	}
	args = append(args, username)
	return exec.Command("userdel", args...).Run()
}

// SetShell updates a user's login shell.
func (m *Manager) SetShell(username, shell string) error {
	if !validName.MatchString(username) {
		return fmt.Errorf("invalid username")
	}
	if shell == "" {
		return fmt.Errorf("shell is required")
	}
	return exec.Command("usermod", "-s", shell, username).Run()
}

// SetPassword updates a user password using chpasswd.
func (m *Manager) SetPassword(username, password string) error {
	if !validName.MatchString(username) {
		return fmt.Errorf("invalid username")
	}
	if password == "" {
		return fmt.Errorf("password is required")
	}

	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader(username + ":" + password + "\n")
	return cmd.Run()
}

// ListGroups parses /etc/group into API records.
func (m *Manager) ListGroups() ([]Group, error) {
	data, err := os.ReadFile("/etc/group")
	if err != nil {
		return nil, err
	}

	var out []Group
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 4 {
			continue
		}
		gid, _ := strconv.Atoi(parts[2])
		members := []string{}
		if parts[3] != "" {
			members = strings.Split(parts[3], ",")
		}
		out = append(out, Group{Name: parts[0], GID: gid, Members: members})
	}
	return out, nil
}
