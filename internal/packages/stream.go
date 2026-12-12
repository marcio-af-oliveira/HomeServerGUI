package packages

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// BuildUpdateCommand returns an allowlisted repository refresh/check command.
func (m *Manager) BuildUpdateCommand() ([]string, error) {
	if !m.Available() {
		return nil, fmt.Errorf("no package manager detected")
	}
	return sanitizeCommand(m.detected.UpdateCmd)
}

// BuildUpgradeCommand returns an allowlisted upgrade command.
func (m *Manager) BuildUpgradeCommand(specificPackages []string) ([]string, error) {
	if !m.Available() {
		return nil, fmt.Errorf("no package manager detected")
	}

	for _, p := range specificPackages {
		if !validatePackageName(p) {
			return nil, fmt.Errorf("invalid package name: %s", p)
		}
	}

	var cmd []string
	switch m.detected.Name {
	case "apt":
		if len(specificPackages) > 0 {
			cmd = append([]string{"apt-get", "-y", "-o", "Dpkg::Options::=--force-confold", "install", "--only-upgrade"}, specificPackages...)
		} else {
			cmd = m.detected.UpgradeCmd
		}
	case "dnf", "yum":
		if len(specificPackages) > 0 {
			cmd = append([]string{"dnf", "-y", "upgrade"}, specificPackages...)
		} else {
			cmd = m.detected.UpgradeCmd
		}
	case "pacman":
		if len(specificPackages) > 0 {
			cmd = append([]string{"pacman", "-Syu", "--noconfirm"}, specificPackages...)
		} else {
			cmd = m.detected.UpgradeCmd
		}
	case "zypper":
		if len(specificPackages) > 0 {
			cmd = append([]string{"zypper", "-y", "update"}, specificPackages...)
		} else {
			cmd = m.detected.UpgradeCmd
		}
	case "apk":
		if len(specificPackages) > 0 {
			cmd = append([]string{"apk", "upgrade"}, specificPackages...)
		} else {
			cmd = m.detected.UpgradeCmd
		}
	default:
		cmd = m.detected.UpgradeCmd
	}

	return sanitizeCommand(cmd)
}

func sanitizeCommand(cmd []string) ([]string, error) {
	if len(cmd) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	filtered := make([]string, 0, len(cmd))
	for _, part := range cmd {
		if part == "&&" || part == ";" {
			continue
		}
		filtered = append(filtered, part)
	}
	if len(filtered) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	return filtered, nil
}

// StreamCommand runs one allowlisted command and emits stdout/stderr lines.
func (m *Manager) StreamCommand(timeout time.Duration, command []string, onLine func(text string, stderr bool)) (int, error) {
	if len(command) == 0 {
		return -1, fmt.Errorf("empty command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a")

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return -1, err
	}
	if err := cmd.Start(); err != nil {
		return -1, err
	}

	emit := func(r io.Reader, isStderr bool) {
		s := bufio.NewScanner(r)
		for s.Scan() {
			onLine(s.Text(), isStderr)
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		emit(stdout, false)
	}()
	go func() {
		defer wg.Done()
		emit(stderr, true)
	}()
	wg.Wait()

	err = cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return -1, fmt.Errorf("timed out after %s", timeout)
	}
	if err == nil {
		return 0, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		code := ee.ExitCode()
		if m.NonFatalUpdateExitCode(command, code) {
			return code, nil
		}
		return code, err
	}
	return -1, err
}

// NonFatalUpdateExitCode marks package-manager specific exits that still mean
// success for an update/check step.
func (m *Manager) NonFatalUpdateExitCode(command []string, code int) bool {
	if code == 0 || len(command) == 0 {
		return code == 0
	}
	base := command[0]
	if (m.detected.Name == "dnf" || m.detected.Name == "yum") && code == 100 {
		return strings.Contains(base, "dnf") || strings.Contains(base, "yum")
	}
	return false
}
