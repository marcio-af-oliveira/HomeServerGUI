package users

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// UserInfo represents a system user.
type UserInfo struct {
	Username string   `json:"username"`
	UID      int      `json:"uid"`
	GID      int      `json:"gid"`
	Comment  string   `json:"comment"`
	HomeDir  string   `json:"home_dir"`
	Shell    string   `json:"shell"`
	Groups   []string `json:"groups"`
	IsSystem bool     `json:"is_system"`
	Password string   `json:"-"` // Never expose
}

// GroupInfo represents a system group.
type GroupInfo struct {
	Name   string   `json:"name"`
	GID    int      `json:"gid"`
	Members []string `json:"members"`
}

// Manager handles user and group operations.
type Manager struct {
	passwdPath string
	shadowPath string
	groupPath  string
}

// NewManager creates a new user manager.
func NewManager() *Manager {
	return &Manager{
		passwdPath: "/etc/passwd",
		shadowPath: "/etc/shadow",
		groupPath:  "/etc/group",
	}
}

// ListUsers returns all system users.
func (m *Manager) ListUsers(includeSystem bool) ([]UserInfo, error) {
	data, err := ioutil.ReadFile(m.passwdPath)
	if err != nil {
		return nil, err
	}

	var users []UserInfo
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Split(line, ":")
		if len(fields) < 7 {
			continue
		}

		uid, _ := strconv.Atoi(fields[2])
		gid, _ := strconv.Atoi(fields[3])

		user := UserInfo{
			Username: fields[0],
			UID:      uid,
			GID:      gid,
			Comment:  fields[4],
			HomeDir:  fields[5],
			Shell:    fields[6],
			IsSystem: uid < 1000,
		}

		// Get group memberships
		user.Groups = m.getUserGroups(fields[0])

		if !includeSystem && user.IsSystem {
			continue
		}

		users = append(users, user)
	}

	return users, nil
}

// GetUser returns details for a specific user.
func (m *Manager) GetUser(username string) (*UserInfo, error) {
	users, err := m.ListUsers(true)
	if err != nil {
		return nil, err
	}

	for _, u := range users {
		if u.Username == username {
			return &u, nil
		}
	}

	return nil, fmt.Errorf("user %s not found", username)
}

// getUserGroups returns group names a user belongs to.
func (m *Manager) getUserGroups(username string) []string {
	data, err := ioutil.ReadFile(m.groupPath)
	if err != nil {
		return nil
	}

	var groups []string
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		fields := strings.Split(line, ":")
		if len(fields) < 4 {
			continue
		}
		members := strings.Split(fields[3], ",")
		for _, member := range members {
			if member == username {
				groups = append(groups, fields[0])
			}
		}
	}

	return groups
}

// ListGroups returns all system groups.
func (m *Manager) ListGroups() ([]GroupInfo, error) {
	data, err := ioutil.ReadFile(m.groupPath)
	if err != nil {
		return nil, err
	}

	var groups []GroupInfo
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Split(line, ":")
		if len(fields) < 4 {
			continue
		}

		gid, _ := strconv.Atoi(fields[2])
		members := strings.Split(fields[3], ",")

		// Remove empty members
		var validMembers []string
		for _, m := range members {
			if m != "" {
				validMembers = append(validMembers, m)
			}
		}

		groups = append(groups, GroupInfo{
			Name:     fields[0],
			GID:      gid,
			Members:  validMembers,
		})
	}

	return groups, nil
}

// CreateUser creates a new system user.
func (m *Manager) CreateUser(username, password, shell, homeDir string, groups []string) error {
	args := []string{"-m"} // Create home directory
	if shell != "" {
		args = append(args, "-s", shell)
	}
	if homeDir != "" {
		args = append(args, "-d", homeDir)
	}
	if len(groups) > 0 {
		args = append(args, "-G", strings.Join(groups, ","))
	}
	args = append(args, username)

	if err := exec.Command("useradd", args...).Run(); err != nil {
		return err
	}

	if password != "" {
		return m.SetPassword(username, password)
	}

	return nil
}

// DeleteUser removes a system user.
func (m *Manager) DeleteUser(username string, removeHome bool) error {
	args := []string{}
	if removeHome {
		args = append(args, "-r")
	}
	args = append(args, username)
	return exec.Command("userdel", args...).Run()
}

// SetPassword sets a user's password.
func (m *Manager) SetPassword(username, password string) error {
	cmd := exec.Command("chpasswd")
	input := fmt.Sprintf("%s:%s", username, password)
	cmd.Stdin = strings.NewReader(input)
	return cmd.Run()
}

// SetShell changes a user's default shell.
func (m *Manager) SetShell(username, shell string) error {
	return exec.Command("usermod", "-s", shell, username).Run()
}

// AddToGroup adds a user to a group.
func (m *Manager) AddToGroup(username, group string) error {
	return exec.Command("usermod", "-aG", group, username).Run()
}

// RemoveFromGroup removes a user from a group.
func (m *Manager) RemoveFromGroup(username, group string) error {
	// Get current groups
	groups, err := m.ListGroups()
	if err != nil {
		return err
	}

	var targetGroup *GroupInfo
	for i := range groups {
		if groups[i].Name == group {
			targetGroup = &groups[i]
			break
		}
	}

	if targetGroup == nil {
		return fmt.Errorf("group %s not found", group)
	}

	// Remove user from group members
	var newMembers []string
	for _, m := range targetGroup.Members {
		if m != username {
			newMembers = append(newMembers, m)
		}
	}

	// Use gpasswd to remove user
	return exec.Command("gpasswd", "-d", username, group).Run()
}