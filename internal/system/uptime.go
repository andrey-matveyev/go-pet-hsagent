package system

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// UptimeReader reads system uptime
type UptimeReader interface {
	// ReadUptime reads /proc/uptime and returns a formatted uptime string.
	ReadUptime() (string, error)
}

// LinuxUptimeReader reads system uptime from /proc/uptime on Linux.
type LinuxUptimeReader struct{}

// ReadUptime reads /proc/uptime and returns a formatted uptime string.
func (r *LinuxUptimeReader) ReadUptime() (string, error) {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return "", fmt.Errorf("empty /proc/uptime")
	}
	uptimeSeconds, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return "", err
	}
	totalMinutes := int(uptimeSeconds) / 60
	days := totalMinutes / (24 * 60)
	hours := (totalMinutes % (24 * 60)) / 60
	minutes := totalMinutes % 60
	if days > 0 {
		return fmt.Sprintf("%dd / %dh", days, hours), nil
	}
	return fmt.Sprintf("%dh / %dm", hours, minutes), nil
}
