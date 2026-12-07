package system

import (
	"fmt"
	"testing"
)

// --- CPUCoreUsage tests ---

func TestCPUCoreUsage_Fields(t *testing.T) {
	u := CPUCoreUsage{CoreID: "cpu0", Usage: 42.5}
	if u.CoreID != "cpu0" {
		t.Errorf("CoreID = %q, want %q", u.CoreID, "cpu0")
	}
	if u.Usage != 42.5 {
		t.Errorf("Usage = %f, want %f", u.Usage, 42.5)
	}
}

func TestCPUCoreUsage_ZeroValues(t *testing.T) {
	u := CPUCoreUsage{}
	if u.CoreID != "" {
		t.Errorf("expected empty CoreID, got %q", u.CoreID)
	}
	if u.Usage != 0 {
		t.Errorf("expected zero Usage, got %f", u.Usage)
	}
}

// --- MemInfo tests ---

func TestMemInfo_Fields(t *testing.T) {
	m := MemInfo{
		TotalRAMBytes:  8192 * 1024,
		UsedRAMBytes:   4096 * 1024,
		RAMUsagePct:    50.0,
		TotalSwapBytes: 2048 * 1024,
		UsedSwapBytes:  512 * 1024,
		SwapUsagePct:   25.0,
	}
	if m.TotalRAMBytes != 8192*1024 {
		t.Errorf("TotalRAMBytes = %f, want %f", m.TotalRAMBytes, float64(8192*1024))
	}
	if m.RAMUsagePct != 50.0 {
		t.Errorf("RAMUsagePct = %f, want %f", m.RAMUsagePct, 50.0)
	}
	if m.SwapUsagePct != 25.0 {
		t.Errorf("SwapUsagePct = %f, want %f", m.SwapUsagePct, 25.0)
	}
}

// --- pct tests ---

func TestPct(t *testing.T) {
	tests := []struct {
		used, total float64
		want        float64
	}{
		{0, 100, 0},
		{50, 100, 50},
		{100, 100, 100},
		{10, 0, 0}, // total is zero -> avoid division by zero
		{0, 0, 0},
	}
	for _, tt := range tests {
		if got := pct(tt.used, tt.total); got != tt.want {
			t.Errorf("pct(%f, %f) = %f, want %f", tt.used, tt.total, got, tt.want)
		}
	}
}

// --- Uptime formatting tests ---

func TestUptimeFormatting(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
	}{
		{0, "0h / 0m"},
		{59, "0h / 0m"},
		{60, "0h / 1m"},
		{3600, "1h / 0m"},
		{3661, "1h / 1m"},
		{90061, "1d / 1h"}, // 1 day + 1 hour + 1 second
		{172800, "2d / 0h"}, // exactly 2 days
	}

	for _, tt := range tests {
		totalMinutes := int(tt.seconds) / 60
		days := totalMinutes / (24 * 60)
		hours := (totalMinutes % (24 * 60)) / 60
		minutes := totalMinutes % 60

		var got string
		if days > 0 {
			got = fmt.Sprintf("%dd / %dh", days, hours)
		} else {
			got = fmt.Sprintf("%dh / %dm", hours, minutes)
		}
		if got != tt.want {
			t.Errorf("uptime %.0fs: got %q, want %q", tt.seconds, got, tt.want)
		}
	}
}

// --- ExtractBaseDevice tests ---

func TestExtractBaseDevice(t *testing.T) {
	tests := []struct {
		device string
		want   string
	}{
		{"sda1", "sda"},
		{"sda", "sda"},
		{"sda12", "sda"},
		{"nvme0n1p1", "nvme0n1"},
		{"nvme0n1", "nvme0n1"},
		{"nvme1p12", "nvme1"},
		{"mmcblk0p1", "mmcblk0p"},
		{"xvda1", "xvda"},
		{"vda", "vda"},
		{"", ""},
		{"nvme", "nvme"}, // no 'p' separator -> return as-is
		{"nvme0n1p", "nvme0n1p"}, // 'p' at end, Atoi("") fails -> return as-is
		{"nvme0n1pa", "nvme0n1pa"}, // 'p' followed by non-numeric -> return as-is
	}
	for _, tt := range tests {
		if got := ExtractBaseDevice(tt.device); got != tt.want {
			t.Errorf("ExtractBaseDevice(%q) = %q, want %q", tt.device, got, tt.want)
		}
	}
}

// --- Fake interface implementations (for testing dependency injection) ---

type fakeCPUReader struct {
	usage []CPUCoreUsage
	err   error
}

func (f *fakeCPUReader) ReadCPUUsage() ([]CPUCoreUsage, error) {
	return f.usage, f.err
}

type fakeMemReader struct {
	memInfo *MemInfo
	err     error
}

func (f *fakeMemReader) ReadMemInfo() (*MemInfo, error) {
	return f.memInfo, f.err
}

type fakeUptimeReader struct {
	uptime string
	err    error
}

func (f *fakeUptimeReader) ReadUptime() (string, error) {
	return f.uptime, f.err
}

type fakeDiskDetector struct {
	diskType string
}

func (f *fakeDiskDetector) DetectDiskType(mountPath string) string {
	return f.diskType
}

type fakeDMIReader struct {
	model string
}

func (f *fakeDMIReader) ReadServerModel() string {
	return f.model
}

func TestFakeCPUReader_ImplementsInterface(t *testing.T) {
	var _ CPUStatReader = (*fakeCPUReader)(nil)
	f := &fakeCPUReader{
		usage: []CPUCoreUsage{{CoreID: "Overall", Usage: 10.0}},
	}
	usage, err := f.ReadCPUUsage()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(usage) != 1 || usage[0].CoreID != "Overall" || usage[0].Usage != 10.0 {
		t.Errorf("unexpected usage: %+v", usage)
	}
}

func TestFakeMemReader_ImplementsInterface(t *testing.T) {
	var _ MemInfoReader = (*fakeMemReader)(nil)
	f := &fakeMemReader{
		memInfo: &MemInfo{TotalRAMBytes: 1024, RAMUsagePct: 10.0},
	}
	info, err := f.ReadMemInfo()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.TotalRAMBytes != 1024 || info.RAMUsagePct != 10.0 {
		t.Errorf("unexpected memInfo: %+v", info)
	}
}

func TestFakeUptimeReader_ImplementsInterface(t *testing.T) {
	var _ UptimeReader = (*fakeUptimeReader)(nil)
	f := &fakeUptimeReader{uptime: "1h / 30m"}
	up, err := f.ReadUptime()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if up != "1h / 30m" {
		t.Errorf("unexpected uptime: %q", up)
	}
}

func TestFakeDiskDetector_ImplementsInterface(t *testing.T) {
	var _ DiskTypeDetector = (*fakeDiskDetector)(nil)
	f := &fakeDiskDetector{diskType: "SSD"}
	if got := f.DetectDiskType("/"); got != "SSD" {
		t.Errorf("DetectDiskType = %q, want %q", got, "SSD")
	}
}

func TestFakeDMIReader_ImplementsInterface(t *testing.T) {
	var _ DMIReader = (*fakeDMIReader)(nil)
	f := &fakeDMIReader{model: "FakeServer Model"}
	if got := f.ReadServerModel(); got != "FakeServer Model" {
		t.Errorf("ReadServerModel = %q, want %q", got, "FakeServer Model")
	}
}
