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

var (
	validTableType = regexp.MustCompile(`^(gpt|msdos)$`)
	validFS        = regexp.MustCompile(`^(ext4|xfs|btrfs|exfat|vfat|ntfs)$`)
	validLabel     = regexp.MustCompile(`^[a-zA-Z0-9._ -]{0,64}$`)
	partPathRe     = regexp.MustCompile(`^/dev/((sd[a-z]+|vd[a-z]+|xvd[a-z]+)[0-9]+|nvme[0-9]+n[0-9]+p[0-9]+|mmcblk[0-9]+p[0-9]+)$`)
	diskPathRe     = regexp.MustCompile(`^/dev/(sd[a-z]+|vd[a-z]+|xvd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)$`)
	trailNumRe     = regexp.MustCompile(`([0-9]+)$`)
)

// Critical mounts cannot be used for destructive operations.
var criticalMounts = map[string]bool{
	"/":         true,
	"/boot":     true,
	"/boot/efi": true,
}

type CreatePartitionRequest struct {
	Disk            string `json:"disk"`
	TableType       string `json:"table_type"`
	PartitionType   string `json:"partition_type"`
	FilesystemHint  string `json:"filesystem_hint"`
	Start           string `json:"start"`
	End             string `json:"end"`
	Name            string `json:"name"`
	ConfirmTarget   string `json:"confirm_target"`
}

type DeletePartitionRequest struct {
	Partition     string `json:"partition"`
	ConfirmTarget string `json:"confirm_target"`
}

type FormatPartitionRequest struct {
	Partition     string `json:"partition"`
	Filesystem    string `json:"filesystem"`
	Label         string `json:"label"`
	ConfirmTarget string `json:"confirm_target"`
}

type SetLabelRequest struct {
	Partition   string `json:"partition"`
	Filesystem  string `json:"filesystem"`
	Label       string `json:"label"`
	PartName    string `json:"part_name"`
}

type CommandAvailability struct {
	Filesystem string `json:"filesystem"`
	Tool       string `json:"tool"`
	Available  bool   `json:"available"`
}

func isPartitionDevice(path string) bool {
	return partPathRe.MatchString(path)
}

func isDiskDevice(path string) bool {
	return diskPathRe.MatchString(path)
}

func parseProcMounts() (map[string]string, error) {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	res := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		parts := strings.Fields(s.Text())
		if len(parts) < 2 {
			continue
		}
		res[parts[0]] = parts[1]
	}
	return res, nil
}

func parseSwaps() (map[string]bool, error) {
	f, err := os.Open("/proc/swaps")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	res := map[string]bool{}
	s := bufio.NewScanner(f)
	first := true
	for s.Scan() {
		if first {
			first = false
			continue
		}
		parts := strings.Fields(s.Text())
		if len(parts) > 0 {
			res[parts[0]] = true
		}
	}
	return res, nil
}

func (m *Manager) ensureSafeTarget(partition string) error {
	mounts, err := parseProcMounts()
	if err == nil {
		if mount, ok := mounts[partition]; ok {
			if criticalMounts[mount] {
				return fmt.Errorf("refusing operation on critical system mount %s (%s)", mount, partition)
			}
			return fmt.Errorf("refusing operation on mounted partition %s (%s)", mount, partition)
		}
	}
	swaps, err := parseSwaps()
	if err == nil && swaps[partition] {
		return fmt.Errorf("refusing operation on active swap partition: %s", partition)
	}
	return nil
}

func (m *Manager) CreatePartition(req CreatePartitionRequest) error {
	if !isDiskDevice(req.Disk) {
		return fmt.Errorf("invalid disk path")
	}
	if req.Start == "" || req.End == "" {
		return fmt.Errorf("start and end are required")
	}
	if req.TableType != "" && !validTableType.MatchString(req.TableType) {
		return fmt.Errorf("table_type must be gpt or msdos")
	}
	ptype := req.PartitionType
	if ptype == "" {
		ptype = "primary"
	}
	if ptype != "primary" && ptype != "logical" && ptype != "extended" {
		return fmt.Errorf("unsupported partition type")
	}
	if req.FilesystemHint != "" && !validFS.MatchString(req.FilesystemHint) {
		return fmt.Errorf("unsupported filesystem hint")
	}
	if req.Name != "" && !validLabel.MatchString(req.Name) {
		return fmt.Errorf("invalid partition name")
	}

	if req.TableType != "" {
		if req.ConfirmTarget != req.Disk {
			return fmt.Errorf("confirmation must match disk path to change partition table")
		}
		if err := runCmd("parted", "-s", req.Disk, "mklabel", req.TableType); err != nil {
			return err
		}
	}

	args := []string{"-s", req.Disk, "mkpart", ptype}
	if req.FilesystemHint != "" {
		args = append(args, req.FilesystemHint)
	}
	args = append(args, req.Start, req.End)
	if err := runCmd("parted", args...); err != nil {
		return err
	}

	if req.Name != "" {
		idx, err := m.findNewestPartitionIndex(req.Disk)
		if err == nil && idx > 0 {
			_ = runCmd("parted", "-s", req.Disk, "name", strconv.Itoa(idx), req.Name)
		}
	}
	_ = runCmd("partprobe", req.Disk)
	return nil
}

func (m *Manager) findNewestPartitionIndex(disk string) (int, error) {
	out, err := exec.Command("lsblk", "-nr", "-o", "NAME", disk).Output()
	if err != nil {
		return 0, err
	}
	max := 0
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		tail := trailNumRe.FindStringSubmatch(name)
		if len(tail) < 2 {
			continue
		}
		n, _ := strconv.Atoi(tail[1])
		if n > max {
			max = n
		}
	}
	return max, nil
}

func (m *Manager) DeletePartition(req DeletePartitionRequest) error {
	if !isPartitionDevice(req.Partition) {
		return fmt.Errorf("invalid partition path")
	}
	if req.ConfirmTarget != req.Partition {
		return fmt.Errorf("confirmation text must match partition path")
	}
	if err := m.ensureSafeTarget(req.Partition); err != nil {
		return err
	}
	disk, idx, err := diskAndPartIndex(req.Partition)
	if err != nil {
		return err
	}
	if err := runCmd("parted", "-s", disk, "rm", strconv.Itoa(idx)); err != nil {
		return err
	}
	_ = runCmd("partprobe", disk)
	return nil
}

func diskAndPartIndex(partition string) (string, int, error) {
	base := filepath.Base(partition)
	if strings.HasPrefix(base, "nvme") || strings.HasPrefix(base, "mmcblk") {
		parts := regexp.MustCompile(`^(.*)p([0-9]+)$`).FindStringSubmatch(base)
		if len(parts) != 3 {
			return "", 0, fmt.Errorf("could not parse partition path")
		}
		idx, _ := strconv.Atoi(parts[2])
		return "/dev/" + parts[1], idx, nil
	}
	parts := regexp.MustCompile(`^([a-zA-Z]+)([0-9]+)$`).FindStringSubmatch(base)
	if len(parts) != 3 {
		return "", 0, fmt.Errorf("could not parse partition path")
	}
	idx, _ := strconv.Atoi(parts[2])
	return "/dev/" + parts[1], idx, nil
}

func mkfsToolFor(fsName string) (string, []string) {
	switch fsName {
	case "ext4":
		return "mkfs.ext4", []string{"-F"}
	case "xfs":
		return "mkfs.xfs", []string{"-f"}
	case "btrfs":
		return "mkfs.btrfs", []string{"-f"}
	case "exfat":
		return "mkfs.exfat", nil
	case "vfat":
		return "mkfs.vfat", nil
	case "ntfs":
		return "mkfs.ntfs", []string{"-F", "-f"}
	default:
		return "", nil
	}
}

func (m *Manager) FormatPartition(req FormatPartitionRequest) error {
	if !isPartitionDevice(req.Partition) {
		return fmt.Errorf("invalid partition path")
	}
	if !validFS.MatchString(req.Filesystem) {
		return fmt.Errorf("unsupported filesystem: %s", req.Filesystem)
	}
	if req.ConfirmTarget != req.Partition {
		return fmt.Errorf("confirmation text must match partition path")
	}
	if req.Label != "" && !validLabel.MatchString(req.Label) {
		return fmt.Errorf("invalid label")
	}
	if err := m.ensureSafeTarget(req.Partition); err != nil {
		return err
	}
	tool, prefix := mkfsToolFor(req.Filesystem)
	if tool == "" {
		return fmt.Errorf("no mkfs tool for filesystem: %s", req.Filesystem)
	}
	if _, err := exec.LookPath(tool); err != nil {
		return fmt.Errorf("missing format tool: %s", tool)
	}
	args := append([]string{}, prefix...)
	if req.Label != "" {
		switch req.Filesystem {
		case "ext4", "xfs", "btrfs", "ntfs":
			args = append(args, "-L", req.Label)
		case "exfat", "vfat":
			args = append(args, "-n", req.Label)
		}
	}
	args = append(args, req.Partition)
	return runCmd(tool, args...)
}

func (m *Manager) SetLabel(req SetLabelRequest) error {
	if !isPartitionDevice(req.Partition) {
		return fmt.Errorf("invalid partition path")
	}
	if req.Filesystem != "" && !validFS.MatchString(req.Filesystem) {
		return fmt.Errorf("unsupported filesystem")
	}
	if !validLabel.MatchString(req.Label) {
		return fmt.Errorf("invalid label")
	}
	fsName := req.Filesystem
	if fsName == "" {
		out, err := exec.Command("lsblk", "-no", "FSTYPE", req.Partition).Output()
		if err != nil {
			return err
		}
		fsName = strings.TrimSpace(string(out))
	}

	switch fsName {
	case "ext4":
		return runCmd("e2label", req.Partition, req.Label)
	case "xfs":
		return runCmd("xfs_admin", "-L", req.Label, req.Partition)
	case "btrfs":
		mountedAt, err := mountedAt(req.Partition)
		if err != nil {
			return fmt.Errorf("btrfs label change needs the partition mounted")
		}
		return runCmd("btrfs", "filesystem", "label", mountedAt, req.Label)
	case "exfat":
		return runCmd("exfatlabel", req.Partition, req.Label)
	case "vfat":
		return runCmd("fatlabel", req.Partition, req.Label)
	case "ntfs":
		return runCmd("ntfslabel", req.Partition, req.Label)
	default:
		return fmt.Errorf("unsupported filesystem for label update: %s", fsName)
	}
}

func mountedAt(partition string) (string, error) {
	mounts, err := parseProcMounts()
	if err != nil {
		return "", err
	}
	mount := mounts[partition]
	if mount == "" {
		return "", fmt.Errorf("not mounted")
	}
	return mount, nil
}

func (m *Manager) SetPartitionName(partition, partName string) error {
	if !isPartitionDevice(partition) {
		return fmt.Errorf("invalid partition path")
	}
	if !validLabel.MatchString(partName) {
		return fmt.Errorf("invalid partition name")
	}
	disk, idx, err := diskAndPartIndex(partition)
	if err != nil {
		return err
	}
	return runCmd("parted", "-s", disk, "name", strconv.Itoa(idx), partName)
}

func (m *Manager) FormatToolAvailability() []CommandAvailability {
	fss := []string{"ext4", "xfs", "btrfs", "exfat", "vfat", "ntfs"}
	out := make([]CommandAvailability, 0, len(fss))
	for _, fsName := range fss {
		tool, _ := mkfsToolFor(fsName)
		_, err := exec.LookPath(tool)
		out = append(out, CommandAvailability{Filesystem: fsName, Tool: tool, Available: err == nil})
	}
	return out
}

func (m *Manager) EnsureMountPointPermissions(path, mode, owner string) error {
	if !validMountPoint.MatchString(path) {
		return fmt.Errorf("invalid mount point")
	}
	if mode != "" {
		if !regexp.MustCompile(`^[0-7]{3,4}$`).MatchString(mode) {
			return fmt.Errorf("invalid chmod mode")
		}
		if err := runCmd("chmod", mode, path); err != nil {
			return err
		}
	}
	if owner != "" {
		if !regexp.MustCompile(`^[a-zA-Z0-9_.-]+(:[a-zA-Z0-9_.-]+)?$`).MatchString(owner) {
			return fmt.Errorf("invalid owner format")
		}
		if err := runCmd("chown", owner, path); err != nil {
			return err
		}
	}
	return nil
}
