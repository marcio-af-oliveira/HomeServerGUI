package metrics

import (
"bufio"
"fmt"
"io/ioutil"
"os/exec"
"path/filepath"
"strconv"
"strings"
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
Present       bool     `json:"present"`
Vendor        string   `json:"vendor"`
Model         string   `json:"model"`
UsagePercent  float64  `json:"usage_percent"`
MemoryTotal   uint64   `json:"memory_total_mb"`
MemoryUsed    uint64   `json:"memory_used_mb"`
Temperature   float64  `json:"temperature_celsius"`
Driver        string   `json:"driver"`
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

// Collector collects system metrics using only stdlib /proc and /sys reads.
type Collector struct {
prevNetStats map[string]int64
prevNetTime  int64
prevCPUStats []CPUStat
prevCPUTime  int64
}

// CPUStat holds /proc/stat CPU line data.
type CPUStat struct {
User   uint64
Nice   uint64
System uint64
Idle   uint64
IOwait uint64
IRQ    uint64
SoftIRQ uint64
Steal  uint64
Guest  uint64
GuestNice uint64
Total  uint64
}

// NewCollector creates a new metrics collector.
func NewCollector() *Collector {
return &Collector{
prevNetStats: make(map[string]int64),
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
func (c *Collector) readProcStatCPU() ([]CPUStat, error) {
data, err := ioutil.ReadFile("/proc/stat")
if err != nil {
return nil, err
}

var stats []CPUStat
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

stat := CPUStat{}
for i, f := range fields[1:] {
v, err := strconv.ParseUint(f, 10, 64)
if err != nil {
continue
}
switch i {
case 0:
stat.User = v
case 1:
stat.Nice = v
case 2:
stat.System = v
case 3:
stat.Idle = v
case 4:
stat.IOwait = v
case 5:
stat.IRQ = v
case 6:
stat.SoftIRQ = v
case 7:
stat.Steal = v
case 8:
stat.Guest = v
case 9:
stat.GuestNice = v
}
stat.Total += v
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

// First stat is aggregate ("cpu"), rest are per-core ("cpu0", "cpu1", ...)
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
// c.prevCPUTime = nowTime() // Not needed for this implementation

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

func (c *Collector) cpuPercentDelta(prev, curr CPUStat) float64 {
prevIdle := prev.Idle + prev.IOwait
currIdle := curr.Idle + curr.IOwait
prevNonIdle := prev.User + prev.Nice + prev.System + prev.IRQ + prev.SoftIRq + prev.Steal
currNonIdle := curr.User + curr.Nice + curr.System + curr.IRQ + curr.SoftIRq + curr.Steal

prevTotal := prevIdle + prevNonIdle
currTotal := currIdle + currNonIdle

totalDelta := currTotal - prevTotal
idleDelta := currIdle - prevIdle

if totalDelta <= 0 {
return 0
}
return float64(totalDelta-idleDelta) / float64(totalDelta) * 100.0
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
fields := strings.Fields(string(data))
if len(fields) < 3 {
return 0, 0, 0
}
l1, _ := strconv.ParseFloat(fields[0], 64)
l5, _ := strconv.ParseFloat(fields[1], 64)
l15, _ := strconv.ParseFloat(fields[2], 64)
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

// ... rest of the file
