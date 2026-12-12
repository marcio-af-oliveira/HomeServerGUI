package services

import (
	"bufio"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var unitNameRe = regexp.MustCompile(`^[a-zA-Z0-9@._:-]+\.service$`)

// Unit represents a systemd service unit.
type Unit struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	LoadState        string `json:"load_state"`
	ActiveState      string `json:"active_state"`
	SubState         string `json:"sub_state"`
	UnitFileState    string `json:"unit_file_state"`
	CanToggleAutoboot bool  `json:"can_toggle_autoboot"`
}

type Manager struct{}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) Available() bool {
	_, err := exec.LookPath("systemctl")
	return err == nil
}

func ValidateUnitName(name string) error {
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid service name")
	}
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		return fmt.Errorf("invalid service name")
	}
	if !unitNameRe.MatchString(name) {
		return fmt.Errorf("service name must match ^[a-zA-Z0-9@._:-]+\\.service$")
	}
	return nil
}

func canToggle(state string) bool {
	return state == "enabled" || state == "disabled"
}

func (m *Manager) List() ([]Unit, error) {
	cmd := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	fileStateByUnit := map[string]string{}
	showCmd := exec.Command("systemctl", "list-unit-files", "--type=service", "--no-legend", "--plain")
	showOut, showErr := showCmd.Output()
	if showErr == nil {
		sc := bufio.NewScanner(strings.NewReader(string(showOut)))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			fileStateByUnit[fields[0]] = fields[1]
		}
	}

	units := []Unit{}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		name := fields[0]
		if err := ValidateUnitName(name); err != nil {
			continue
		}
		desc := ""
		if len(fields) > 5 {
			desc = strings.Join(fields[4:], " ")
		} else {
			desc = fields[4]
		}
		uf := fileStateByUnit[name]
		if uf == "" {
			uf = "unknown"
		}
		units = append(units, Unit{
			Name:              name,
			Description:       desc,
			LoadState:         fields[1],
			ActiveState:       fields[2],
			SubState:          fields[3],
			UnitFileState:     uf,
			CanToggleAutoboot: canToggle(uf),
		})
	}
	return units, nil
}

func (m *Manager) Action(unitName, action string) (string, error) {
	if err := ValidateUnitName(unitName); err != nil {
		return "", err
	}
	switch action {
	case "start", "stop", "restart", "enable", "disable":
	default:
		return "", fmt.Errorf("unsupported action: %s", action)
	}
	out, err := exec.Command("systemctl", action, unitName).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (m *Manager) Logs(unitName string, lines int) (string, error) {
	if err := ValidateUnitName(unitName); err != nil {
		return "", err
	}
	if lines <= 0 || lines > 500 {
		lines = 100
	}
	out, err := exec.Command("journalctl", "-u", unitName, "-n", fmt.Sprintf("%d", lines), "--no-pager").CombinedOutput()
	return string(out), err
}
