package system

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// CPUCoreUsage contains load of a single CPU core
type CPUCoreUsage struct {
	CoreID string
	Usage  float64
}

// CPUStatReader reads CPU statistics
type CPUStatReader interface {
	// ReadCPUUsage reads /proc/stat and returns per-core CPU usage percentages.
	ReadCPUUsage() ([]CPUCoreUsage, error)
}

// LinuxCPUStatReader reads CPU statistics from /proc/stat on Linux.
type LinuxCPUStatReader struct{}

// ReadCPUUsage reads /proc/stat twice with a pause and calculates load per core.
func (r *LinuxCPUStatReader) ReadCPUUsage() ([]CPUCoreUsage, error) {
	readStats := func() (map[string]struct{ idle, total float64 }, error) {
		data, err := os.ReadFile("/proc/stat")
		if err != nil {
			return nil, err
		}
		res := make(map[string]struct{ idle, total float64 })
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(line, "cpu") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 5 {
				continue
			}
			coreName := fields[0]
			var total float64
			for _, f := range fields[1:] {
				v, _ := strconv.ParseFloat(f, 64)
				total += v
			}
			idle, _ := strconv.ParseFloat(fields[4], 64)
			res[coreName] = struct{ idle, total float64 }{idle: idle, total: total}
		}
		return res, nil
	}

	stat1, err := readStats()
	if err != nil {
		return nil, err
	}
	time.Sleep(200 * time.Millisecond)
	stat2, err := readStats()
	if err != nil {
		return nil, err
	}

	var results []CPUCoreUsage
	for core, s1 := range stat1 {
		s2, ok := stat2[core]
		if !ok {
			continue
		}
		idleDelta := s2.idle - s1.idle
		totalDelta := s2.total - s1.total
		usage := 0.0
		if totalDelta > 0 {
			usage = (1.0 - idleDelta/totalDelta) * 100
		}
		if core == "cpu" {
			core = "Overall"
		}
		results = append(results, CPUCoreUsage{CoreID: core, Usage: usage})
	}
	return results, nil
}
