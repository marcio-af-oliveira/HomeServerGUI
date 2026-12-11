package metrics

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// CPUInfo represents CPU metrics.
type CPUInfo struct {
	UsagePercent   float64   `json:"usage_percent"`
	PerCore        []float64 `json:"per_core"`
	Load1          float64   `json:"load_1"`
	Load5          float64   `json:"load_5"`
	Load15         float64   `json:"load_15"`
	Model          string    `json:"model"`
	Cores          int       `json:"cores"`
	Temperature    float64   `json:"temperature_celsius"`
}

// MemoryInfo represents memory and swap metrics.
type MemoryInfo struct {
	Total             uint64  `json:"total"`
	Available         uint64  `json:"available"`
	Used              uint64  `json:"used"`
	Free              uint64  `json:"free"`
	Cached            uint64  `json:"cached"`
	Buffers           uint64  `json:"buffers"`
	UsedPercent       float64 `json:"used_percent"`
	SwapTotal         uint64  `json:"swap_total"`
	SwapUsed          uint64  `json:"swap_used"`
	SwapFree          uint64  `json:"swap_free"`
	SwapUsedPercent   float64 `json:"swap_used_percent"`
}

// Temperature represents a temperature reading.
type Temperature struct {
	Label  string  `json:"label"`
	Value  float64 `json:"value_celsius"`
	High   float64 `json:"high_celsius"`
	Crit   float64 `json:"crit_celsius"`
}

// GPUInfo represents GPU metrics.
type GPUInfo struct {
	Present       bool    `json:"present"`
	Vendor        string  `json:"vendor"`
	Model         string  `json:"model"`
	UsagePercent  float64 `json:"usage_percent"`
	MemoryTotal   uint64  `json:"memory_total_mb"`
	MemoryUsed    uint64  `json:"memory_used_mb"`
	Temperature   float64 `json:"temperature_celsius"`
	Driver        string  `json:"driver"`
}

// NetworkInfo represents network interface metrics.
type NetworkInfo struct {
	Interface   string  `json:"interface"`
	IPAddress   string  `json:"ip_address"`
	BytesSent   uint64  `json:"bytes_sent"`
	BytesRecv   uint64  `json:"bytes_recv"`
	SentPerSec  float64 `json:"sent_per_sec"`
	RecvPerSec  float64 `json:"recv_per_sec"`
}

// SystemInfo represents static system information.
type SystemInfo struct {
	Hostname        string `json:"hostname"`
	OS              string `json:"os"`
	Kernel          string `json:"kernel"`
	Uptime          string `json:"uptime"`
	UptimeSeconds   uint64 `json:"uptime_seconds"`
	Platform        string `json:"platform"`
	PlatformFamily  string `json:"platform_family"`
	BootTime        string `json:"boot_time"`
}

// MetricsSnapshot is a complete snapshot of all system metrics.
type MetricsSnapshot struct {
	Timestamp    time.Time      `json:"timestamp"`
	CPU          CPUInfo        `json:"cpu"`
	Memory       MemoryInfo     `json:"memory"`
	Temperatures []Temperature   `json:"temperatures"`
	GPU          GPUInfo        `json:"gpu"`
	Network      []NetworkInfo   `json:"network"`
	System       SystemInfo     `json:"system"`
	DiskUsage    []DiskUsage     `json:"disk_usage"`
}

// DiskUsage represents disk usage for a mount point.
type DiskUsage struct {
	Path         string  `json:"path"`
	Device       string  `json:"device"`
	Total        uint64  `json:"total"`
	Used         uint64  `json:"used"`
	Free         uint64  `json:"free"`
	UsedPercent  float64 `json:"used_percent"`
	InodesTotal  uint64  `json:"inodes_total"`
	InodesUsed   uint64  `json:"inodes_used"`
	InodesFree   uint64  `json:"inodes_free"`
}

// cpuTimeStat holds /proc/stat CPU line data.
type cpuTimeStat struct {
	user      uint64
	nice      uint64
	system    uint64
	idle      uint64
	iowait    uint64
	irq       uint64
	softirq   uint64
	steal     uint64
	guest     uint64
	guestNice uint64
	total     uint64
}

// Collector collects system metrics using only stdlib /proc and /sys reads.
type Collector struct {
	prevNetStats map[string]interface{}
	prevNetTime  time.Time
	prevCPUStats []cpuTimeStat
	prevCPUTime  time.Time
}

// NewCollector creates a new metrics collector.
func NewCollector() *Collector {
	return &Collector{
		prevNetStats: make(map[string]interface{}),
	}
}

// Collect gathers all system metrics using stdlib only.
func (c *Collector) Collect() (*MetricsSnapshot, error) {
	now := time.Now()

	snapshot := &MetricsSnapshot{
		Timestamp: now,
	}

	c.collectCPU(snapshot)
	c.collectMemory(snapshot)
	c.collectTemperatures(snapshot)
	snapshot.GPU = c.collectGPU()
	c.collectNetwork(snapshot, now)
	c.collectSystemInfo(snapshot)
	c.collectDiskUsage(snapshot)

	return snapshot, nil
}

// readProcStatCPU parses /proc/stat CPU lines.
func (c *Collector) readProcStatCPU() ([]cpuTimeStat, error) {
	data, err := ioutil.ReadFile("/proc/stat")
	if err != nil {
		return nil, err
	}

	var stats []cpuTimeStat
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		stat := cpuTimeStat{}
		for i, f := range fields[1:] {
			val, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				continue
			}
			switch i {
			case 0:
				stat.user = val
			case 1:
				stat.nice = val
			case 2:
				stat.system = val
			case 3:
				stat.idle = val
			case 4:
				stat.iowait = val
			case 5:
				stat.irq = val
			case 6:
				stat.softirq = val
			case 7:
				stat.steal = val
			case 8:
				stat.guest = val
			case 9:
				stat.guestNice = val
			}
			stat.total += val
		}
		stats = append(stats, stat)
	}

	return stats, nil
}

func (c *Collector) collectCPU(snapshot *MetricsSnapshot) {
	stats, err := c.readProcStatCPU()
	if err != nil || len(stats) == 0 {
		snapshot.CPU = CPUInfo{}
		return
	}

	aggregate := stats[0]
	perCore := stats[1:]

	var perCorePct []float64
	if len(c.prevCPUStats) > 0 && len(perCore) == len(c.prevCPUStats)-1 {
		for i := 0; i < len(perCore); i++ {
			pct := c.cpuPercentDelta(c.prevCPUStats[i+1], perCore[i])
			perCorePct = append(perCorePct, pct)
		}
	} else {
		perCorePct = make([]float64, len(perCore))
	}

	var overallPct float64
	if len(c.prevCPUStats) > 0 {
		overallPct = c.cpuPercentDelta(c.prevCPUStats[0], aggregate)
	}

	c.prevCPUStats = stats
	c.prevCPUTime = nowTime()

	model := c.readCPUModel()
	cores := len(perCore)

	load1, load5, load15 := c.readLoadAvg()
	temp := c.readCPUTemperature()

	snapshot.CPU = CPUInfo{
		UsagePercent:   overallPct,
		PerCore:        perCorePct,
		Load1:          load1,
		Load5:          load5,
		Load15:         load15,
		Model:          model,
		Cores:          cores,
		Temperature:    temp,
	}
}

func (c *Collector) cpuPercentDelta(prev, curr cpuTimeStat) float64 {
	prevIdle := prev.idle + prev.iowait
	currIdle := curr.idle + curr.iowait
	prevNonIdle := prev.user + prev.nice + prev.system + prev.irq + prev.softirq + prev.steal
	currNonIdle := curr.user + curr.nice + curr.system + curr.irq + curr.softirq + curr.steal

	prevTotal := prevIdle + prevNonIdle
	currTotal := currIdle + currNonIdle

	totalDelta := currTotal - prevTotal
	idleDelta := currIdle - prevIdle

	if totalDelta <= 0 {
		return 0
	}
	return float64(totalDelta-idleDelta) / float64(totalDelta) * 100.0
}

func nowTime() time.Time {
	return time.Now()
}

func (c *Collector) readCPUModel() string {
	data, err := ioutil.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "unknown"
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "model name") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return "unknown"
}

func (c *Collector) readLoadAvg() (float64, float64, float64) {
	data, err := ioutil.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	parts := strings.Fields(string(data))
	if len(parts) < 3 {
		return 0, 0, 0
	}
	l1, _ := strconv.ParseFloat(parts[0], 64)
	l5, _ := strconv.ParseFloat(parts[1], 64)
	l15, _ := strconv.ParseFloat(parts[2], 64)
	return l1, l5, l15
}

func (c *Collector) readCPUTemperature() float64 {
	zones := []string{
		"/sys/class/thermal/thermal_zone0/temp",
		"/sys/class/thermal/thermal_zone1/temp",
	}
	for _, z := range zones {
		data, err := ioutil.ReadFile(z)
		if err != nil {
			continue
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err == nil && val > 0 {
			return val / 1000.0
		}
	}
	return 0
}

func (c *Collector) collectMemory(snapshot *MetricsSnapshot) {
	v := c.readMemInfo()
	snapshot.Memory = v
}

func (c *Collector) readMemInfo() MemoryInfo {
	data, err := ioutil.ReadFile("/proc/meminfo")
	if err != nil {
		return MemoryInfo{}
	}

	mem := MemoryInfo{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		val, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "MemTotal":
			mem.Total = val * 1024
		case "MemAvailable":
			mem.Available = val * 1024
		case "MemFree":
			mem.Free = val * 1024
		case "Cached":
			mem.Cached = val * 1024
		case "Buffers":
			mem.Buffers = val * 1024
		case "SwapTotal":
			mem.SwapTotal = val * 1024
		case "SwapFree":
			mem.SwapFree = val * 1024
		}
	}

	if mem.Used == 0 && mem.Total > 0 {
		mem.Used = mem.Total - mem.Available - mem.Buffers - mem.Cached
		if mem.Used < 0 {
			mem.Used = 0
		}
	}
	if mem.SwapTotal > 0 {
		mem.SwapUsed = mem.SwapTotal - mem.SwapFree
	}
	if mem.Total > 0 {
		mem.UsedPercent = float64(mem.Used) / float64(mem.Total) * 100.0
	}
	if mem.SwapTotal > 0 {
		mem.SwapUsedPercent = float64(mem.SwapUsed) / float64(mem.SwapTotal) * 100.0
	}

	return mem
}

func (c *Collector) collectTemperatures(snapshot *MetricsSnapshot) {
	thermalDir := "/sys/class/thermal"
	entries, err := ioutil.ReadDir(thermalDir)
	if err != nil {
		snapshot.Temperatures = []Temperature{}
		return
	}

	var temps []Temperature
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "thermal_zone") {
			continue
		}

		zonePath := filepath.Join(thermalDir, entry.Name())
		tempFile := filepath.Join(zonePath, "temp")
		typeFile := filepath.Join(zonePath, "type")

		typeData, err := ioutil.ReadFile(typeFile)
		if err != nil {
			continue
		}
		label := strings.TrimSpace(string(typeData))

		tempData, err := ioutil.ReadFile(tempFile)
		if err != nil {
			continue
		}

		tempStr := strings.TrimSpace(string(tempData))
		tempMillisec, err := strconv.ParseInt(tempStr, 10, 64)
		if err != nil {
			continue
		}

		temps = append(temps, Temperature{
			Label:  label,
			Value:  float64(tempMillisec) / 1000.0,
		})
	}

	if temps == nil {
		temps = []Temperature{}
	}
	snapshot.Temperatures = temps
}

func (c *Collector) collectGPU() GPUInfo {
	gpu := GPUInfo{}

	if output, err := runCommand("nvidia-smi", "--query-gpu=name,driver_version,memory.total,memory.used,utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits"); err == nil {
		gpu.Present = true
		gpu.Vendor = "NVIDIA"
		parts := strings.Split(strings.TrimSpace(output), ",")
		if len(parts) >= 6 {
			gpu.Model = strings.TrimSpace(parts[0])
			gpu.Driver = strings.TrimSpace(parts[1])
			if memTotal, err := strconv.ParseUint(strings.TrimSpace(parts[2]), 10, 64); err == nil {
				gpu.MemoryTotal = memTotal
			}
			if memUsed, err := strconv.ParseUint(strings.TrimSpace(parts[3]), 10, 64); err == nil {
				gpu.MemoryUsed = memUsed
			}
			if util, err := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64); err == nil {
				gpu.UsagePercent = util
			}
			if temp, err := strconv.ParseFloat(strings.TrimSpace(parts[5]), 64); err == nil {
				gpu.Temperature = temp
			}
		}
		return gpu
	}

	if output, err := runCommand("vcgencmd", "measure_temp"); err == nil {
		gpu.Present = true
		gpu.Vendor = "Raspberry Pi"
		gpu.Model = "VideoCore"
		output = strings.TrimSpace(output)
		output = strings.TrimPrefix(output, "temp=")
		output = strings.TrimSuffix(output, "'C")
		if temp, err := strconv.ParseFloat(output, 64); err == nil {
			gpu.Temperature = temp
		}
		return gpu
	}

	return gpu
}

type netStat struct {
	bytesSent uint64
	bytesRecv uint64
}

type netIface struct {
	Name string
	Addrs []string
}

func (c *Collector) collectNetwork(snapshot *MetricsSnapshot, now time.Time) {
	interfaces, err := c.readNetInterfaces()
	if err != nil {
		snapshot.Network = []NetworkInfo{}
		return
	}

	stats, err := c.readNetDev()
	if err != nil {
		snapshot.Network = []NetworkInfo{}
		return
	}

	var netInfos []NetworkInfo
	for _, iface := range interfaces {
		if iface.Name == "lo" {
			continue
		}

		var sent, recv uint64
		if s, ok := stats[iface.Name]; ok {
			sent = s.bytesSent
			recv = s.bytesRecv
		}

		var sentPerSec, recvPerSec float64
		if prev, ok := c.prevNetStats[iface.Name].(netStat); ok && !c.prevNetTime.IsZero() {
			elapsed := now.Sub(c.prevNetTime).Seconds()
			if elapsed > 0 {
				sentPerSec = float64(sent-prev.bytesSent) / elapsed
				recvPerSec = float64(recv-prev.bytesRecv) / elapsed
			}
		}

		var ipAddr string
		for _, addr := range iface.Addrs {
			ipAddr = addr
			if strings.Contains(ipAddr, "/") {
				ipAddr = strings.Split(ipAddr, "/")[0]
			}
			if !strings.Contains(ipAddr, ":") {
				break
			}
		}

		netInfos = append(netInfos, NetworkInfo{
			Interface:   iface.Name,
			IPAddress:   ipAddr,
			BytesSent:   sent,
			BytesRecv:   recv,
			SentPerSec:  sentPerSec,
			RecvPerSec:  recvPerSec,
		})

		c.prevNetStats[iface.Name] = netStat{bytesSent: sent, bytesRecv: recv}
	}
	c.prevNetTime = now

	if netInfos == nil {
		netInfos = []NetworkInfo{}
	}
	snapshot.Network = netInfos
}

func (c *Collector) readNetInterfaces() ([]netIface, error) {
	data, err := ioutil.ReadFile("/proc/net/dev")
	if err != nil {
		return nil, err
	}

	var ifaces []netIface
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		if lineNum <= 2 {
			continue
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		colonIdx := strings.Index(line, ":")
		if colonIdx == -1 {
			continue
		}
		name := strings.TrimSpace(line[:colonIdx])
		ifaces = append(ifaces, netIface{Name: name})
	}

	return ifaces, nil
}

func (c *Collector) readNetDev() (map[string]netStat, error) {
	data, err := ioutil.ReadFile("/proc/net/dev")
	if err != nil {
		return nil, err
	}

	stats := make(map[string]netStat)
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		if lineNum <= 2 {
			continue
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		colonIdx := strings.Index(line, ":")
		if colonIdx == -1 {
			continue
		}
		name := strings.TrimSpace(line[:colonIdx])
		rest := strings.TrimSpace(line[colonIdx+1:])
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			continue
		}
		bytesRecv, _ := strconv.ParseUint(fields[0], 10, 64)
		bytesSent, _ := strconv.ParseUint(fields[8], 10, 64)
		stats[name] = netStat{bytesSent: bytesSent, bytesRecv: bytesRecv}
	}

	return stats, nil
}

func (c *Collector) collectSystemInfo(snapshot *MetricsSnapshot) {
	info := SystemInfo{}

	if h, err := ioutil.ReadFile("/etc/hostname"); err == nil {
		info.Hostname = strings.TrimSpace(string(h))
	}

	if data, err := ioutil.ReadFile("/proc/version"); err == nil {
		parts := strings.Fields(string(data))
		if len(parts) >= 3 {
			info.Kernel = parts[2]
		}
	}

	if data, err := ioutil.ReadFile("/etc/os-release"); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(data)))
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				info.OS = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			}
			if strings.HasPrefix(line, "ID=") {
				info.Platform = strings.TrimPrefix(line, "ID=")
			}
			if strings.HasPrefix(line, "ID_LIKE=") {
				info.PlatformFamily = strings.TrimPrefix(line, "ID_LIKE=")
			}
		}
	}

	if data, err := ioutil.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 1 {
			uptimeSec, err := strconv.ParseFloat(fields[0], 64)
			if err == nil {
				sec := uint64(uptimeSec)
				info.UptimeSeconds = sec
				days := sec / 86400
				hours := (sec % 86400) / 3600
				mins := (sec % 3600) / 60
				info.Uptime = fmt.Sprintf("%dd %dh %dm", days, hours, mins)
			}
		}
	}

	if data, err := ioutil.ReadFile("/proc/stat"); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(data)))
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "btime ") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					bt, err := strconv.ParseUint(fields[1], 10, 64)
					if err == nil {
						t := time.Unix(int64(bt), 0)
						info.BootTime = t.Format("2006-01-02 15:04:05")
					}
				}
				break
			}
		}
	}

	snapshot.System = info
}

func (c *Collector) collectDiskUsage(snapshot *MetricsSnapshot) {
	data, err := ioutil.ReadFile("/proc/mounts")
	if err != nil {
		snapshot.DiskUsage = []DiskUsage{}
		return
	}

	var usage []DiskUsage
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		device := fields[0]
		mountPoint := fields[1]

		if strings.HasPrefix(mountPoint, "/sys") ||
			strings.HasPrefix(mountPoint, "/proc") ||
			strings.HasPrefix(mountPoint, "/dev") ||
			strings.HasPrefix(mountPoint, "/run") {
			continue
		}

		u, err := c.getDiskUsage(mountPoint, device)
		if err != nil {
			continue
		}
		usage = append(usage, u)
	}

	if usage == nil {
		usage = []DiskUsage{}
	}
	snapshot.DiskUsage = usage
}

func (c *Collector) getDiskUsage(path, device string) (DiskUsage, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return DiskUsage{}, err
	}

	total := stat.Blocks * uint64(stat.Bsize)
	free := stat.Bfree * uint64(stat.Bsize)
	used := total - free

	var usedPercent float64
	if total > 0 {
		usedPercent = float64(used) / float64(total) * 100.0
	}

	var inodesTotal, inodesFree, inodesUsed uint64
	inodesTotal = stat.Files
	inodesFree = stat.Ffree
	inodesUsed = inodesTotal - inodesFree

	return DiskUsage{
		Path:         path,
		Device:       device,
		Total:        total,
		Used:         used,
		Free:         free,
		UsedPercent:  usedPercent,
		InodesTotal:  inodesTotal,
		InodesUsed:   inodesUsed,
		InodesFree:   inodesFree,
	}, nil
}

func runCommand(name string, args ...string) (string, error) {
	output, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func formatUptime(seconds uint64) string {
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	mins := (seconds % 3600) / 60
	return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
}

func formatBootTime(sec uint64) string {
	t := time.Unix(int64(sec), 0)
	return t.Format("2006-01-02 15:04:05")
}

func (c *Collector) readLoadAvg() (float64, float64, float64) {
	data, err := ioutil.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	parts := strings.Fields(string(data))
	if len(parts) < 3 {
		return 0, 0, 0
	}
	l1, _ := strconv.ParseFloat(parts[0], 64)
	l5, _ := strconv.ParseFloat(parts[1], 64)
	l15, _ := strconv.ParseFloat(parts[2], 64)
	return l1, l5, l15
}

func (c *Collector) readCPUTemperature() float64 {
	zones := []string{
		"/sys/class/thermal/thermal_zone0/temp",
		"/sys/class/thermal/thermal_zone1/temp",
	}
	for _, z := range zones {
		data, err := ioutil.ReadFile(z)
		if err != nil {
			continue
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err == nil && val > 0 {
			return val / 1000.0
		}
	}
	return 0
}

func runCommand(name string, args ...string) (string, error) {
	output, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func formatUptime(seconds uint64) string {
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	mins := (seconds % 3600) / 60
	return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
}

func formatBootTime(sec uint64) string {
	t := time.Unix(int64(sec), 0)
	return t.Format("2006-01-02 15:04:05")
}