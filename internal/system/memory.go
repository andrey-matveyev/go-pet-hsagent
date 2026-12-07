package system

import (
	"os"
	"strconv"
	"strings"
)

// MemInfo contains RAM and Swap info from /proc/meminfo
type MemInfo struct {
	TotalRAMBytes  float64
	UsedRAMBytes   float64
	RAMUsagePct    float64
	TotalSwapBytes float64
	UsedSwapBytes  float64
	SwapUsagePct   float64
}

// MemInfoReader reads memory information
type MemInfoReader interface {
	// ReadMemInfo reads /proc/meminfo and returns memory statistics.
	ReadMemInfo() (*MemInfo, error)
}

// LinuxMemInfoReader reads memory information from /proc/meminfo on Linux.
type LinuxMemInfoReader struct{}

// ReadMemInfo reads /proc/meminfo and returns memory statistics.
func (r *LinuxMemInfoReader) ReadMemInfo() (*MemInfo, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return nil, err
	}

	var memTotal, memAvailable, swapTotal, swapFree float64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseFloat(fields[1], 64)
		valBytes := val * 1024
		switch fields[0] {
		case "MemTotal:":
			memTotal = valBytes
		case "MemAvailable:":
			memAvailable = valBytes
		case "SwapTotal:":
			swapTotal = valBytes
		case "SwapFree:":
			swapFree = valBytes
		}
	}

	usedRAM := memTotal - memAvailable
	usedSwap := swapTotal - swapFree
	return &MemInfo{
		TotalRAMBytes:  memTotal,
		UsedRAMBytes:   usedRAM,
		RAMUsagePct:    pct(usedRAM, memTotal),
		TotalSwapBytes: swapTotal,
		UsedSwapBytes:  usedSwap,
		SwapUsagePct:   pct(usedSwap, swapTotal),
	}, nil
}

func pct(used, total float64) float64 {
	if total > 0 {
		return (used / total) * 100
	}
	return 0
}
