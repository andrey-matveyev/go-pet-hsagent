package system

import (
	"os"
	"strings"
)

// DMIReader reads DMI information
type DMIReader interface {
	// ReadServerModel reads the hardware model from DMI data.
	ReadServerModel() string
}

// LinuxDMIReader reads DMI information from /sys/class/dmi/id on Linux.
type LinuxDMIReader struct{}

// ReadServerModel reads hardware model from DMI.
func (d *LinuxDMIReader) ReadServerModel() string {
	data, err := os.ReadFile("/sys/class/dmi/id/product_name")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
