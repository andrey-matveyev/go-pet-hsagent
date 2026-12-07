package system

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// DiskTypeDetector detects disk type (SSD/HDD)
type DiskTypeDetector interface {
	// DetectDiskType determines the disk type (SSD/HDD/Unknown) for a given mount path.
	DetectDiskType(mountPath string) string
}

// LinuxDiskTypeDetector detects disk type by reading /proc/mounts and
// /sys/block/*/queue/rotational on Linux.
type LinuxDiskTypeDetector struct{}

// DetectDiskType determines disk type (SSD/HDD) by mount path.
func (d *LinuxDiskTypeDetector) DetectDiskType(mountPath string) string {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return "Unknown"
	}
	var deviceName string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == mountPath {
			deviceName = fields[0]
			break
		}
	}
	if deviceName == "" {
		return "Unknown"
	}
	deviceName = strings.TrimPrefix(deviceName, "/dev/")
	baseDevice := ExtractBaseDevice(deviceName)

	rotRaw, err := os.ReadFile(fmt.Sprintf("/sys/block/%s/queue/rotational", baseDevice))
	if err != nil {
		return "Unknown"
	}
	if strings.TrimSpace(string(rotRaw)) == "0" {
		return "SSD"
	}
	return "HDD"
}

// ExtractBaseDevice extracts base block device name (sda1 -> sda, nvme0n1p1 -> nvme0n1).
func ExtractBaseDevice(device string) string {
	if strings.HasPrefix(device, "nvme") {
		if idx := strings.LastIndex(device, "p"); idx > 0 {
			if _, err := strconv.Atoi(device[idx+1:]); err == nil {
				return device[:idx]
			}
		}
		return device
	}
	for i := len(device) - 1; i >= 0; i-- {
		if device[i] < '0' || device[i] > '9' {
			return device[:i+1]
		}
	}
	return device
}
