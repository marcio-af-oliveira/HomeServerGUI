package metrics

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Snapshot contains a minimal system metrics payload for the dashboard.
type Snapshot struct {
	Timestamp  time.Time `json:"timestamp"`
	Load1      float64   `json:"load_1"`
	Load5      float64   `json:"load_5"`
	Load15     float64   `json:"load_15"`
	MemAlloc   uint64    `json:"mem_alloc"`
	MemSys     uint64    `json:"mem_sys"`
	NumGoroute int       `json:"num_goroutines"`
}

// Collector gathers process and host metrics without CGO.
type Collector struct{}

// NewCollector creates a metrics collector.
func NewCollector() *Collector {
	return &Collector{}
}

// Collect returns a metrics snapshot.
func (c *Collector) Collect() (*Snapshot, error) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	l1, l5, l15 := readLoadAvg()

	return &Snapshot{
		Timestamp:  time.Now().UTC(),
		Load1:      l1,
		Load5:      l5,
		Load15:     l15,
		MemAlloc:   mem.Alloc,
		MemSys:     mem.Sys,
		NumGoroute: runtime.NumGoroutine(),
	}, nil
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
