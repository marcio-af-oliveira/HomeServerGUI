package packages

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	quickTimeout = 2 * time.Minute
	longTimeout  = 45 * time.Minute
)

// run executes a command with a deadline and a non-interactive, locale-neutral
// environment, so package tools never wait for input and their output stays
// parseable.
func run(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a")
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s", timeout)
	}
	return out, err
}

// PackageManager represents a detected package manager.
type PackageManager struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Command     string `json:"command"`
	UpdateCmd   []string `json:"-"`
	SearchCmd   []string `json:"-"`
	UpgradeCmd  []string `json:"-"`
	ListCmd     []string `json:"-"`
	Available   bool   `json:"available"`
}

// Package represents a software package.
type Package struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Size        string `json:"size"`
	Repository  string `json:"repository"`
}

// UpdateResult represents the result of an update/upgrade operation.
type UpdateResult struct {
	Success  bool   `json:"success"`
	Output   string `json:"output"`
	Error    string `json:"error"`
	Packages int    `json:"packages"`
}

// Manager abstracts package management across different Linux distributions.
type Manager struct {
	detected PackageManager
	managers []PackageManager

	statusMu sync.Mutex
	status   UpdateStatus
}

// allowedPackageChars defines allowed characters in package names.
var allowedPackageChars = regexp.MustCompile(`^[a-zA-Z0-9._:+-]+$`)

// NewManager auto-detects the available package manager on the system.
func NewManager() *Manager {
	m := &Manager{
		managers: []PackageManager{
			{
				Name:        "apt",
				DisplayName: "APT (Debian/Ubuntu)",
				Command:     "apt-get",
				UpdateCmd:   []string{"apt-get", "update"},
				SearchCmd:   []string{"apt", "list", "--installed"},
				UpgradeCmd:  []string{"apt-get", "-y", "-o", "Dpkg::Options::=--force-confold", "upgrade"},
				ListCmd:     []string{"apt", "list", "--installed"},
				Available:   commandExists("apt-get"),
			},
			{
				Name:        "dnf",
				DisplayName: "DNF (Fedora/RHEL)",
				Command:     "dnf",
				UpdateCmd:   []string{"dnf", "check-update"},
				SearchCmd:   []string{"dnf", "list", "installed"},
				UpgradeCmd:  []string{"dnf", "-y", "upgrade"},
				ListCmd:     []string{"dnf", "list", "installed"},
				Available:   commandExists("dnf"),
			},
			{
				Name:        "yum",
				DisplayName: "YUM (RHEL/CentOS)",
				Command:     "yum",
				UpdateCmd:   []string{"yum", "check-update"},
				SearchCmd:   []string{"yum", "list", "installed"},
				UpgradeCmd:  []string{"yum", "-y", "update"},
				ListCmd:     []string{"yum", "list", "installed"},
				Available:   commandExists("yum"),
			},
			{
				Name:        "pacman",
				DisplayName: "Pacman (Arch)",
				Command:     "pacman",
				UpdateCmd:   []string{"pacman", "-Sy"},
				SearchCmd:   []string{"pacman", "-Q"},
				UpgradeCmd:  []string{"pacman", "-Syu", "--noconfirm"},
				ListCmd:     []string{"pacman", "-Q"},
				Available:   commandExists("pacman"),
			},
			{
				Name:        "zypper",
				DisplayName: "Zypper (openSUSE)",
				Command:     "zypper",
				UpdateCmd:   []string{"zypper", "refresh"},
				SearchCmd:   []string{"zypper", "search", "--installed-only"},
				UpgradeCmd:  []string{"zypper", "-y", "update"},
				ListCmd:     []string{"zypper", "search", "--installed-only"},
				Available:   commandExists("zypper"),
			},
			{
				Name:        "apk",
				DisplayName: "APK (Alpine)",
				Command:     "apk",
				UpdateCmd:   []string{"apk", "update"},
				SearchCmd:   []string{"apk", "list", "--installed"},
				UpgradeCmd:  []string{"apk", "upgrade"},
				ListCmd:     []string{"apk", "list", "--installed"},
				Available:   commandExists("apk"),
			},
		},
	}

	for _, pm := range m.managers {
		if pm.Available {
			m.detected = pm
			break
		}
	}

	return m
}

// commandExists checks if a command is available on the system.
func commandExists(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// Detected returns the detected package manager.
func (m *Manager) Detected() PackageManager {
	return m.detected
}

// Available returns true if a package manager was detected.
func (m *Manager) Available() bool {
	return m.detected.Name != ""
}

// validatePackageName ensures a package name contains only safe characters and
// cannot be mistaken for a command-line option.
func validatePackageName(name string) bool {
	return !strings.HasPrefix(name, "-") && allowedPackageChars.MatchString(name)
}

// Update refreshes package repositories.
func (m *Manager) Update() UpdateResult {
	if !m.Available() {
		return UpdateResult{
			Success: false,
			Error:   "no package manager detected",
		}
	}

	cmdParts := m.detected.UpdateCmd
	var filtered []string
	for _, p := range cmdParts {
		if p == "&&" {
			continue
		}
		filtered = append(filtered, p)
	}

	output, err := run(longTimeout, filtered[0], filtered[1:]...)
	if err != nil {
		return UpdateResult{
			Success: false,
			Output:  string(output),
			Error:   err.Error(),
		}
	}

	return UpdateResult{
		Success: true,
		Output:  string(output),
	}
}

// List returns all installed packages.
func (m *Manager) List() ([]Package, error) {
	if !m.Available() {
		return nil, fmt.Errorf("no package manager detected")
	}

	if m.detected.Name == "apt" {
		return listDpkg()
	}

	cmdParts := m.detected.ListCmd
	output, err := run(quickTimeout, cmdParts[0], cmdParts[1:]...)
	if err != nil {
		return nil, err
	}

	return m.parsePackageList(string(output), m.detected.Name)
}

// listDpkg lists installed Debian packages. dpkg-query is used instead of
// parsing `apt list`, whose output is not stable and varies per package state.
func listDpkg() ([]Package, error) {
	out, err := run(quickTimeout, "dpkg-query", "-W", "-f", "${db:Status-Abbrev}\t${Package}\t${Version}\t${binary:Summary}\n")
	if err != nil {
		return nil, fmt.Errorf("dpkg-query failed: %v", err)
	}

	pkgs := []Package{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) < 3 || !strings.HasPrefix(f[0], "ii") {
			continue
		}
		p := Package{Name: f[1], Version: f[2], Status: "installed"}
		if len(f) == 4 {
			p.Description = f[3]
		}
		pkgs = append(pkgs, p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Name < pkgs[j].Name })
	return pkgs, nil
}

// parsePackageList parses package manager output into Package structs.
func (m *Manager) parsePackageList(output, pmName string) ([]Package, error) {
	var packages []Package
	lines := strings.Split(output, "\n")

	switch pmName {
	case "apt":
		aptRe := regexp.MustCompile(`^([^/]+)/([^,]+),now\s+(\S+)\s+\[installed\]`)
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Listing...") {
				continue
			}
			if matches := aptRe.FindStringSubmatch(line); matches != nil {
				packages = append(packages, Package{
					Name:    matches[1],
					Version: matches[2],
					Status:  "installed",
				})
			}
		}
	case "dnf", "yum":
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Last metadata") || strings.HasPrefix(line, "Installed Packages") {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				nameVer := strings.Split(parts[0], "-")
				name := strings.Join(nameVer[:len(nameVer)-1], "-")
				packages = append(packages, Package{
					Name:    name,
					Version: parts[0],
					Status:  "installed",
				})
			}
		}
	case "pacman":
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				packages = append(packages, Package{
					Name:    parts[0],
					Version: parts[1],
					Status:  "installed",
				})
			}
		}
	case "zypper":
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Repository") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "S |") {
				continue
			}
			parts := strings.Split(line, "|")
			if len(parts) >= 2 {
				name := strings.TrimSpace(parts[1])
				version := ""
				if len(parts) >= 3 {
					version = strings.TrimSpace(parts[2])
				}
				packages = append(packages, Package{
					Name:    name,
					Version: version,
					Status:  "installed",
				})
			}
		}
	case "apk":
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "-", 3)
			if len(parts) >= 2 {
				packages = append(packages, Package{
					Name:    parts[0],
					Version: parts[1],
					Status:  "installed",
				})
			}
		}
	}

	sort.Slice(packages, func(i, j int) bool {
		return packages[i].Name < packages[j].Name
	})

	return packages, nil
}

// Search searches for packages matching the query.
func (m *Manager) Search(query string) ([]Package, error) {
	if !m.Available() {
		return nil, fmt.Errorf("no package manager detected")
	}

	if !validatePackageName(query) {
		return nil, fmt.Errorf("invalid package query: %s", query)
	}

	var searchCmd []string
	switch m.detected.Name {
	case "apt":
		searchCmd = []string{"apt", "search", query}
	case "dnf", "yum":
		searchCmd = []string{"dnf", "search", query}
	case "pacman":
		searchCmd = []string{"pacman", "-Ss", query}
	case "zypper":
		searchCmd = []string{"zypper", "search", query}
	case "apk":
		searchCmd = []string{"apk", "search", query}
	default:
		searchCmd = m.detected.SearchCmd
	}

	output, err := run(quickTimeout, searchCmd[0], searchCmd[1:]...)
	if err != nil {
		return nil, err
	}

	return m.parseSearchResults(string(output), m.detected.Name, query)
}

func (m *Manager) parseSearchResults(output, pmName, query string) ([]Package, error) {
	var packages []Package
	lines := strings.Split(output, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		switch pmName {
		case "apt":
			aptRe := regexp.MustCompile(`^([^/]+)/(\S+)\s+(\S+)\s+(\S+)`)
			if matches := aptRe.FindStringSubmatch(line); matches != nil {
				packages = append(packages, Package{
					Name:        matches[1],
					Version:     matches[3],
					Status:      "available",
					Repository:  matches[2],
				})
			}
		case "pacman":
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				nameVer := strings.Split(parts[0], "/")
				name := nameVer[len(nameVer)-1]
				packages = append(packages, Package{
					Name:      name,
					Version:   parts[1],
					Status:    "available",
				})
			}
		default:
			if strings.Contains(line, query) {
				parts := strings.Fields(line)
				if len(parts) >= 1 {
					packages = append(packages, Package{
						Name:     parts[0],
						Status:   "available",
					})
				}
			}
		}
	}

	return packages, nil
}

// Upgrade upgrades packages. If specificPackages is empty, upgrades all.
func (m *Manager) Upgrade(specificPackages []string) UpdateResult {
	if !m.Available() {
		return UpdateResult{
			Success: false,
			Error:   "no package manager detected",
		}
	}

	// Validate all package names
	for _, p := range specificPackages {
		if !validatePackageName(p) {
			return UpdateResult{
				Success: false,
				Error:   fmt.Sprintf("invalid package name: %s", p),
			}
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

	// Filter out shell operators
	var filtered []string
	for _, p := range cmd {
		if p == "&&" {
			continue
		}
		filtered = append(filtered, p)
	}

	output, err := run(longTimeout, filtered[0], filtered[1:]...)
	pkgCount := len(specificPackages)
	if pkgCount == 0 {
		pkgCount = 1
	}

	if err != nil {
		return UpdateResult{
			Success: false,
			Output:  string(output),
			Error:   err.Error(),
			Packages: pkgCount,
		}
	}

	return UpdateResult{
		Success:  true,
		Output:   string(output),
		Packages: pkgCount,
	}
}

// CheckUpdates checks for available updates.
func (m *Manager) CheckUpdates() ([]Package, error) {
	if !m.Available() {
		return nil, fmt.Errorf("no package manager detected")
	}

	if m.detected.Name == "apt" {
		return checkAptUpdates()
	}

	var checkCmd []string
	switch m.detected.Name {
	case "dnf", "yum":
		checkCmd = []string{"dnf", "list", "updates"}
	case "pacman":
		checkCmd = []string{"pacman", "-Qu"}
	case "zypper":
		checkCmd = []string{"zypper", "list-updates"}
	case "apk":
		checkCmd = []string{"apk", "upgrade", "-n"}
	default:
		checkCmd = m.detected.ListCmd
	}

	output, err := run(quickTimeout, checkCmd[0], checkCmd[1:]...)
	if err != nil {
		// Non-zero exit doesn't necessarily mean failure (e.g., no updates available)
	}

	return m.parsePackageList(string(output), m.detected.Name)
}

// aptUpgradable matches `name/suite version arch [upgradable from: old]`.
var aptUpgradable = regexp.MustCompile(`^([^/\s]+)/(\S+)\s+(\S+)\s+(\S+)\s+\[upgradable from: ([^\]]+)\]`)

// checkAptUpdates lists packages that `apt-get upgrade` would update, based on
// the current package index (run Update first to refresh it).
func checkAptUpdates() ([]Package, error) {
	out, err := run(quickTimeout, "apt", "list", "--upgradable")
	if err != nil && len(out) == 0 {
		return nil, err
	}

	pkgs := []Package{}
	for _, line := range strings.Split(string(out), "\n") {
		if m := aptUpgradable.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			pkgs = append(pkgs, Package{
				Name:        m[1],
				Version:     m[3],
				Status:      "upgradable",
				Repository:  m[2],
				Description: "from " + m[5],
			})
		}
	}
	return pkgs, nil
}