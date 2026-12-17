package metrics

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

// MemoryStats captures host RAM usage statistics.
type MemoryStats struct {
	UsedBytes   uint64  `json:"used_bytes"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// DiskStats captures disk space statistics for a specific mount/path.
type DiskStats struct {
	Path        string  `json:"path"`
	UsedBytes   uint64  `json:"used_bytes"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// Snapshot holds a point-in-time summary of host resource metrics.
type Snapshot struct {
	CPUPercent    float64     `json:"cpu_percent"`
	CPUCores      int         `json:"cpu_cores"`
	Memory        MemoryStats `json:"memory"`
	DiskRoot      DiskStats   `json:"disk_root"`
	DiskData      DiskStats   `json:"disk_data"`
	UptimeSeconds uint64      `json:"uptime_seconds"`
	Hostname      string      `json:"hostname"`
	OS            string      `json:"os"`
	Platform      string      `json:"platform"`
	Arch          string      `json:"arch"`
	CollectedAt   time.Time   `json:"collected_at"`
}

// Collector gathers host CPU, memory, disk, and OS metrics with short-lived caching.
type Collector struct {
	dataDir  string
	cacheTTL time.Duration

	mu       sync.Mutex
	cached   *Snapshot
	cachedAt time.Time
}

// NewCollector creates a Collector targeting dataDir with the given cacheTTL (defaults to 1500ms if <= 0).
func NewCollector(dataDir string, cacheTTL time.Duration) *Collector {
	if dataDir == "" {
		dataDir = "/"
	}
	if cacheTTL <= 0 {
		cacheTTL = 1500 * time.Millisecond
	}
	return &Collector{
		dataDir:  dataDir,
		cacheTTL: cacheTTL,
	}
}

// Collect returns a cached Snapshot when fresh or gathers a new one from the host OS.
func (c *Collector) Collect(ctx context.Context) (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cached != nil && time.Since(c.cachedAt) < c.cacheTTL {
		copySnap := *c.cached
		return &copySnap, nil
	}

	cpuPercents, err := cpu.PercentWithContext(ctx, 0, false)
	if err != nil {
		return nil, fmt.Errorf("collect cpu usage: %w", err)
	}
	cpuPct := 0.0
	if len(cpuPercents) > 0 {
		cpuPct = cpuPercents[0]
	}

	cpuCores, err := cpu.CountsWithContext(ctx, true)
	if err != nil || cpuCores <= 0 {
		cpuCores = runtime.NumCPU()
	}

	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collect memory usage: %w", err)
	}

	rootDisk, err := disk.UsageWithContext(ctx, "/")
	if err != nil {
		return nil, fmt.Errorf("collect root disk usage: %w", err)
	}

	dataDisk, err := disk.UsageWithContext(ctx, c.dataDir)
	dataPath := c.dataDir
	if err != nil {
		dataDisk = rootDisk
		dataPath = "/"
	}

	hostInfo, err := host.InfoWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("collect host info: %w", err)
	}

	now := time.Now().UTC()
	snap := &Snapshot{
		CPUPercent: cpuPct,
		CPUCores:   cpuCores,
		Memory: MemoryStats{
			UsedBytes:   vm.Used,
			TotalBytes:  vm.Total,
			UsedPercent: vm.UsedPercent,
		},
		DiskRoot: DiskStats{
			Path:        "/",
			UsedBytes:   rootDisk.Used,
			TotalBytes:  rootDisk.Total,
			UsedPercent: rootDisk.UsedPercent,
		},
		DiskData: DiskStats{
			Path:        dataPath,
			UsedBytes:   dataDisk.Used,
			TotalBytes:  dataDisk.Total,
			UsedPercent: dataDisk.UsedPercent,
		},
		UptimeSeconds: hostInfo.Uptime,
		Hostname:      hostInfo.Hostname,
		OS:            hostInfo.OS,
		Platform:      hostInfo.Platform,
		Arch:          runtime.GOARCH,
		CollectedAt:   now,
	}

	c.cached = snap
	c.cachedAt = now

	copySnap := *snap
	return &copySnap, nil
}
