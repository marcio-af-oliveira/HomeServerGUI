package metrics

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Snapshot provides a dashboard-ready metrics payload.
type Snapshot struct {
	Timestamp time.Time     `json:"timestamp"`
	CPU       CPUStats      `json:"cpu"`
	Memory    MemoryStats   `json:"memory"`
	System    SystemInfo    `json:"system"`
	Network   []NetworkStat `json:"network"`

	// Compatibility fields used by current frontend fallback.
	Load1     float64 `json:"load_1"`
	Load5     float64 `json:"load_5"`
	Load15    float64 `json:"load_15"`
	MemAlloc  uint64  `json:"mem_alloc"`
	MemSys    uint64  `json:"mem_sys"`
	Goroutine int     `json:"num_goroutines"`
}

type CPUStats struct {
	UsagePercent float64 `json:"usage_percent"`
	Load1        float64 `json:"load_1"`
	Load5        float64 `json:"load_5"`
	Load15       float64 `json:"load_15"`
	Cores        int     `json:"cores"`
	Arch         string  `json:"arch"`
}

type MemoryStats struct {
	Total       uint64  `json:"total"`
	Available   uint64  `json:"available"`
	Used        uint64  `json:"used"`
	Free        uint64  `json:"free"`
	Cached      uint64  `json:"cached"`
	Buffers     uint64  `json:"buffers"`
	UsedPercent float64 `json:"used_percent"`
}

type SystemInfo struct {
	Hostname      string `json:"hostname"`
	OS            string `json:"os"`
	Distro        string `json:"distro"`
	Kernel        string `json:"kernel"`
	Uptime        string `json:"uptime"`
	UptimeSeconds uint64 `json:"uptime_seconds"`
}

type NetworkStat struct {
	Interface string `json:"interface"`
	RxBytes   uint64 `json:"rx_bytes"`
	TxBytes   uint64 `json:"tx_bytes"`
}

type cpuSample struct {
	idle  uint64
	total uint64
}

// Collector gathers process and host metrics without CGO.
type Collector struct {
	mu      sync.Mutex
	lastCPU *cpuSample
}

// NewCollector creates a metrics collector.
func NewCollector() *Collector {
	return &Collector{}
}

// Collect returns a metrics snapshot.
func (c *Collector) Collect() (*Snapshot, error) {
	now := time.Now().UTC()
	load1, load5, load15 := readLoadAvg()
	cpuPercent := c.readCPUPercent()
	memory := readMemInfo()
	hostname, _ := os.Hostname()
	uptimeSec := readUptimeSeconds()
	kernel := readKernel()
	network := readNetworkStats()

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	used := uint64(0)
	if memory.Total > memory.Available {
		used = memory.Total - memory.Available
	}

	usedPercent := 0.0
	if memory.Total > 0 {
		usedPercent = (float64(used) / float64(memory.Total)) * 100
	}

	return &Snapshot{
		Timestamp: now,
		CPU: CPUStats{
			UsagePercent: cpuPercent,
			Load1:        load1,
			Load5:        load5,
			Load15:       load15,
			Cores:        runtime.NumCPU(),
			Arch:         runtime.GOARCH,
		},
		Memory: MemoryStats{
			Total:       memory.Total,
			Available:   memory.Available,
			Used:        used,
			Free:        memory.Free,
			Cached:      memory.Cached,
			Buffers:     memory.Buffers,
			UsedPercent: usedPercent,
		},
		System: SystemInfo{
			Hostname:      hostname,
			OS:            runtime.GOOS,
			Distro:        readDistro(),
			Kernel:        kernel,
			Uptime:        formatUptime(uptimeSec),
			UptimeSeconds: uptimeSec,
		},
		Network:   network,
		Load1:     load1,
		Load5:     load5,
		Load15:    load15,
		MemAlloc:  ms.Alloc,
		MemSys:    ms.Sys,
		Goroutine: runtime.NumGoroutine(),
	}, nil
}

var (
	distroOnce sync.Once
	distroName string
)

// readDistro returns PRETTY_NAME from /etc/os-release (cached; it does not change at runtime).
func readDistro() string {
	distroOnce.Do(func() {
		data, err := os.ReadFile("/etc/os-release")
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				distroName = strings.Trim(strings.TrimSpace(v), `"'`)
				return
			}
		}
	})
	return distroName
}

func readLoadAvg() (float64, float64, float64) {
	f, err := os.Open("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	if !s.Scan() {
		return 0, 0, 0
	}
	fields := strings.Fields(s.Text())
	if len(fields) < 3 {
		return 0, 0, 0
	}
	l1, _ := strconv.ParseFloat(fields[0], 64)
	l5, _ := strconv.ParseFloat(fields[1], 64)
	l15, _ := strconv.ParseFloat(fields[2], 64)
	return l1, l5, l15
}

func (c *Collector) readCPUPercent() float64 {
	sample, err := readCPUSample()
	if err != nil {
		return 0
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.lastCPU == nil {
		c.lastCPU = sample
		return 0
	}

	deltaTotal := sample.total - c.lastCPU.total
	deltaIdle := sample.idle - c.lastCPU.idle
	c.lastCPU = sample

	if deltaTotal == 0 {
		return 0
	}

	usage := (1.0 - float64(deltaIdle)/float64(deltaTotal)) * 100
	if usage < 0 {
		return 0
	}
	if usage > 100 {
		return 100
	}
	return usage
}

func readCPUSample() (*cpuSample, error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil, err
	}

	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			break
		}
		var total uint64
		values := make([]uint64, 0, len(fields)-1)
		for _, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				v = 0
			}
			values = append(values, v)
			total += v
		}
		idle := values[3]
		if len(values) > 4 {
			idle += values[4]
		}
		return &cpuSample{idle: idle, total: total}, nil
	}

	return nil, fmt.Errorf("cpu sample not found")
}

type memInfo struct {
	Total     uint64
	Available uint64
	Free      uint64
	Cached    uint64
	Buffers   uint64
}

func readMemInfo() memInfo {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return memInfo{}
	}

	out := memInfo{}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		v, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}
		bytes := v * 1024
		switch strings.TrimSuffix(parts[0], ":") {
		case "MemTotal":
			out.Total = bytes
		case "MemAvailable":
			out.Available = bytes
		case "MemFree":
			out.Free = bytes
		case "Cached":
			out.Cached = bytes
		case "Buffers":
			out.Buffers = bytes
		}
	}
	if out.Available == 0 {
		out.Available = out.Free + out.Cached + out.Buffers
	}
	return out
}

func readUptimeSeconds() uint64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	f, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return uint64(f)
}

func formatUptime(sec uint64) string {
	days := sec / 86400
	sec %= 86400
	hours := sec / 3600
	sec %= 3600
	mins := sec / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	return fmt.Sprintf("%dh %dm", hours, mins)
}

func readKernel() string {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(data))
}

func readNetworkStats() []NetworkStat {
	data, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return nil
	}

	out := []NetworkStat{}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[2:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			continue
		}
		iface := strings.TrimSpace(parts[0])
		fields := strings.Fields(parts[1])
		if len(fields) < 16 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		out = append(out, NetworkStat{Interface: iface, RxBytes: rx, TxBytes: tx})
	}
	return out
}
