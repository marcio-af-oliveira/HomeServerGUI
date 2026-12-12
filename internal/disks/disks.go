package disks

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// BlockDevice represents a block device or partition.
type BlockDevice struct {
	Name        string `json:"name"`
	Size        string `json:"size"`
	SizeBytes   uint64 `json:"size_bytes"`
	Type        string `json:"type"`
	MountPoint  string `json:"mount_point"`
	Filesystem  string `json:"filesystem"`
	UUID        string `json:"uuid"`
	Label       string `json:"label"`
	Model       string `json:"model"`
	Removable   bool   `json:"removable"`
	ReadOnly    bool   `json:"read_only"`
	Mounted     bool   `json:"mounted"`
}

// DiskUsage represents filesystem usage information.
type DiskUsage struct {
	Filesystem  string `json:"filesystem"`
	Size        string `json:"size"`
	Used        string `json:"used"`
	Available   string `json:"available"`
	UsePercent  string `json:"use_percent"`
	MountedOn   string `json:"mounted_on"`
	Type        string `json:"type"`
}

// FstabEntry represents an /etc/fstab entry.
type FstabEntry struct {
	Device  string `json:"device"`
	Mount   string `json:"mount"`
	Type    string `json:"type"`
	Options string `json:"options"`
	Dump    int    `json:"dump"`
	Pass    int    `json:"pass"`
}

// Manager handles disk and storage operations.
type Manager struct {
	fstabPath string
}

// validDeviceName validates device names like /dev/sda1, /dev/nvme0n1p1, etc.
var validDeviceName = regexp.MustCompile(`^/dev/(sd[a-z]+[0-9]*|nvme[0-9]+n[0-9]+p?[0-9]*|vd[a-z]+[0-9]*|xvd[a-z]+[0-9]*|mmcblk[0-9]+p?[0-9]*)$`)

// validMountPoint validates that a mount point is an absolute path.
var validMountPoint = regexp.MustCompile(`^/[a-zA-Z0-9._/-]*$`)

// NewManager creates a new disk manager.
func NewManager() *Manager {
	return &Manager{
		fstabPath: "/etc/fstab",
	}
}

// ListBlockDevices returns all block devices using lsblk.
func (m *Manager) ListBlockDevices() ([]BlockDevice, error) {
	output, err := exec.Command("lsblk", "-P", "-o", "NAME,SIZE,TYPE,MOUNTPOINT,FSTYPE,UUID,LABEL,MODEL,RO,RM").Output()
	if err != nil {
		return nil, err
	}

	var devices []BlockDevice
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := scanner.Text()
		device := parseLSBlkLine(line)
		if device != nil {
			devices = append(devices, *device)
		}
	}

	return devices, nil
}

// lsblkPair matches one KEY="value" pair of `lsblk -P` output. Values may
// contain spaces (MODEL, LABEL), so the line cannot be split on whitespace.
var lsblkPair = regexp.MustCompile(`([A-Z0-9_]+)="([^"]*)"`)

// parseLSBlkLine parses a single lsblk -P output line.
func parseLSBlkLine(line string) *BlockDevice {
	fields := make(map[string]string)
	for _, m := range lsblkPair.FindAllStringSubmatch(line, -1) {
		fields[m[1]] = m[2]
	}

	name, ok := fields["NAME"]
	if !ok {
		return nil
	}

	ro, _ := strconv.ParseBool(fields["RO"])
	rm, _ := strconv.ParseBool(fields["RM"])

	return &BlockDevice{
		Name:        name,
		Size:        fields["SIZE"],
		SizeBytes:   parseSize(fields["SIZE"]),
		Type:        fields["TYPE"],
		MountPoint:  fields["MOUNTPOINT"],
		Filesystem:  fields["FSTYPE"],
		UUID:        fields["UUID"],
		Label:       fields["LABEL"],
		Model:       fields["MODEL"],
		ReadOnly:    ro,
		Removable:   rm,
		Mounted:     fields["MOUNTPOINT"] != "",
	}
}

// parseSize converts a human-readable size to bytes.
func parseSize(sizeStr string) uint64 {
	if sizeStr == "" {
		return 0
	}
	multiplier := uint64(1)
	numStr := sizeStr
	switch sizeStr[len(sizeStr)-1] {
	case 'K', 'k':
		multiplier = 1024
		numStr = sizeStr[:len(sizeStr)-1]
	case 'M', 'm':
		multiplier = 1024 * 1024
		numStr = sizeStr[:len(sizeStr)-1]
	case 'G', 'g':
		multiplier = 1024 * 1024 * 1024
		numStr = sizeStr[:len(sizeStr)-1]
	case 'T', 't':
		multiplier = 1024 * 1024 * 1024 * 1024
		numStr = sizeStr[:len(sizeStr)-1]
	}
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val < 0 {
		return 0
	}
	return uint64(val * float64(multiplier))
}

// ListDiskUsage returns filesystem usage using df.
func (m *Manager) ListDiskUsage() ([]DiskUsage, error) {
	output, err := exec.Command("df", "-h", "-T", "-x", "tmpfs", "-x", "devtmpfs").Output()
	if err != nil {
		return nil, err
	}

	var usages []DiskUsage
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if first {
			first = false
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		usages = append(usages, DiskUsage{
			Filesystem:  fields[0],
			Type:        fields[1],
			Size:        fields[2],
			Used:        fields[3],
			Available:   fields[4],
			UsePercent:  fields[5],
			MountedOn:   fields[6],
		})
	}
	return usages, nil
}

// Mount mounts a device to a mount point with validation.
func (m *Manager) Mount(device, mountPoint string) error {
	if !validDeviceName.MatchString(device) {
		return fmt.Errorf("invalid device name: %s", device)
	}
	if !validMountPoint.MatchString(mountPoint) {
		return fmt.Errorf("invalid mount point: %s", mountPoint)
	}

	cleanMount := filepath.Clean(mountPoint)
	if err := os.MkdirAll(cleanMount, 0755); err != nil {
		return err
	}
	return runCmd("mount", device, cleanMount)
}

// Unmount unmounts a mount point with validation.
func (m *Manager) Unmount(mountPoint string) error {
	if !validMountPoint.MatchString(mountPoint) {
		return fmt.Errorf("invalid mount point: %s", mountPoint)
	}
	return runCmd("umount", mountPoint)
}

// runCmd runs a command and turns a failure into an error carrying the
// command's own message (e.g. "target is busy") instead of "exit status 32".
func runCmd(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return nil
}

// ListFstab returns all /etc/fstab entries.
func (m *Manager) ListFstab() ([]FstabEntry, error) {
	data, err := os.ReadFile(m.fstabPath)
	if err != nil {
		return nil, err
	}

	var entries []FstabEntry
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		dump, _ := strconv.Atoi(fields[4])
		pass, _ := strconv.Atoi(fields[5])
		entries = append(entries, FstabEntry{
			Device:  fields[0],
			Mount:   fields[1],
			Type:    fields[2],
			Options: fields[3],
			Dump:    dump,
			Pass:    pass,
		})
	}
	return entries, nil
}

// AddFstabEntry adds a new entry to /etc/fstab with backup.
func (m *Manager) AddFstabEntry(entry FstabEntry) error {
	if !validDeviceName.MatchString(entry.Device) && entry.Device != "UUID=" && entry.Device != "LABEL=" && !strings.HasPrefix(entry.Device, "UUID=") && !strings.HasPrefix(entry.Device, "LABEL=") {
		return fmt.Errorf("invalid fstab device: %s", entry.Device)
	}
	if !validMountPoint.MatchString(entry.Mount) {
		return fmt.Errorf("invalid fstab mount: %s", entry.Mount)
	}

	data, err := os.ReadFile(m.fstabPath)
	if err != nil {
		return err
	}
	backupPath := m.fstabPath + ".bak"
	if err := os.WriteFile(backupPath, data, 0644); err != nil {
		return err
	}

	line := fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%d\n",
		entry.Device, entry.Mount, entry.Type, entry.Options, entry.Dump, entry.Pass)

	newData := append(data, []byte(line)...)
	return atomicWriteFile(m.fstabPath, newData, 0644)
}

// RemoveFstabEntry removes an entry from /etc/fstab.
func (m *Manager) RemoveFstabEntry(mountPoint string) error {
	if !validMountPoint.MatchString(mountPoint) {
		return fmt.Errorf("invalid mount point: %s", mountPoint)
	}

	data, err := os.ReadFile(m.fstabPath)
	if err != nil {
		return err
	}
	backupPath := m.fstabPath + ".bak"
	_ = os.WriteFile(backupPath, data, 0644)

	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			lines = append(lines, line)
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == mountPoint {
			continue
		}
		lines = append(lines, line)
	}
	return atomicWriteFile(m.fstabPath, []byte(strings.Join(lines, "\n")), 0644)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".fstab.tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}