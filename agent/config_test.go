package main

import (
	"strings"
	"testing"
)

func validConfig() config {
	return config{
		Listener: struct {
			ListenAddress string `toml:"listen_address"`
		}{ListenAddress: "0.0.0.0:50051"},
		Backup: struct {
			SourceDirectory      string `toml:"source_directory"`
			TargetFilesystemUUID string `toml:"target_filesystem_uuid"`
			TargetMountPoint     string `toml:"target_mount_point"`
			TargetXhciPCI        string `toml:"target_xhci_pci"`
			ScheduleWeekday      string `toml:"schedule_weekday"`
			ScheduleTime         string `toml:"schedule_time"`
		}{
			SourceDirectory:      "/mnt/storage",
			TargetFilesystemUUID: "74978d88-ddf2-4773-8907-7deb641f32b8",
			TargetMountPoint:     "/mnt/backup",
			TargetXhciPCI:        "0000:00:14.0",
			ScheduleWeekday:      "Monday",
			ScheduleTime:         "05:00",
		},
		Monitoring: struct {
			Battery    int     `toml:"battery"`
			Cpu        int     `toml:"cpu"`
			Disk       int     `toml:"disk"`
			NeedReboot int     `toml:"need_reboot"`
		}{
			Battery:    5,
			Cpu:        5,
			Disk:       60,
			NeedReboot: 60,
		},
		Limits: struct {
			CpuMaxTemperature   float64 `toml:"cpu_max_temperature"`
			DiskMinFreePercent  float64 `toml:"disk_min_free_percent"`
		}{
			CpuMaxTemperature:   85.0,
			DiskMinFreePercent:  10.0,
		},
	}
}

func TestConfigValidate_ValidConfig(t *testing.T) {
	cfg := validConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Expected no error for valid config, got: %v", err)
	}
}

func TestConfigValidate_EmptyRequiredStrings(t *testing.T) {
	tests := []struct {
		name     string
		modify   func(*config)
		wantErr  string
	}{
		{
			name:    "empty source_directory",
			modify: func(c *config) { c.Backup.SourceDirectory = "" },
			wantErr: "backup.source_directory не может быть пустым",
		},
		{
			name:    "empty target_mount_point",
			modify: func(c *config) { c.Backup.TargetMountPoint = "" },
			wantErr: "backup.target_mount_point не может быть пустым",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.modify(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("Expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error to contain %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestConfigValidate_MonitoringIntervals(t *testing.T) {
	tests := []struct {
		name     string
		modify   func(*config)
		wantErr  string
	}{
		{
			name:    "battery zero",
			modify: func(c *config) { c.Monitoring.Battery = 0 },
			wantErr: "monitoring.battery должен быть больше 0",
		},
		{
			name:    "battery negative",
			modify: func(c *config) { c.Monitoring.Battery = -1 },
			wantErr: "monitoring.battery должен быть больше 0",
		},
		{
			name:    "cpu zero",
			modify: func(c *config) { c.Monitoring.Cpu = 0 },
			wantErr: "monitoring.cpu должен быть больше 0",
		},
		{
			name:    "disk negative",
			modify: func(c *config) { c.Monitoring.Disk = -5 },
			wantErr: "monitoring.disk должен быть больше 0",
		},
		{
			name:    "need_reboot zero",
			modify: func(c *config) { c.Monitoring.NeedReboot = 0 },
			wantErr: "monitoring.need_reboot должен быть больше 0",
		},
		{
			name:    "all valid",
			modify: func(c *config) {},
			wantErr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.modify(&cfg)
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Expected no error, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error to contain %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestConfigValidate_Limits(t *testing.T) {
	tests := []struct {
		name     string
		modify   func(*config)
		wantErr  string
	}{
		{
			name:    "cpu temp below zero",
			modify: func(c *config) { c.Limits.CpuMaxTemperature = -1.0 },
			wantErr: "limits.cpu_max_temperature должен быть в диапазоне 0-150",
		},
		{
			name:    "cpu temp above 150",
			modify: func(c *config) { c.Limits.CpuMaxTemperature = 151.0 },
			wantErr: "limits.cpu_max_temperature должен быть в диапазоне 0-150",
		},
		{
			name:    "disk min pct below zero",
			modify: func(c *config) { c.Limits.DiskMinFreePercent = -0.1 },
			wantErr: "limits.disk_min_free_percent должен быть в диапазоне 0-100",
		},
		{
			name:    "disk min pct above 100",
			modify: func(c *config) { c.Limits.DiskMinFreePercent = 100.1 },
			wantErr: "limits.disk_min_free_percent должен быть в диапазоне 0-100",
		},
		{
			name:    "boundary cpu temp 0",
			modify: func(c *config) { c.Limits.CpuMaxTemperature = 0.0 },
			wantErr: "",
		},
		{
			name:    "boundary cpu temp 150",
			modify: func(c *config) { c.Limits.CpuMaxTemperature = 150.0 },
			wantErr: "",
		},
		{
			name:    "boundary disk min pct 0",
			modify: func(c *config) { c.Limits.DiskMinFreePercent = 0.0 },
			wantErr: "",
		},
		{
			name:    "boundary disk min pct 100",
			modify: func(c *config) { c.Limits.DiskMinFreePercent = 100.0 },
			wantErr: "",
		},
		{
			name:    "all valid",
			modify: func(c *config) {},
			wantErr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.modify(&cfg)
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Expected no error, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error to contain %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestConfigValidate_UUID(t *testing.T) {
	tests := []struct {
		name     string
		uuid     string
		wantErr  string
	}{
		{
			name:     "empty uuid is allowed",
			uuid:     "",
			wantErr:  "",
		},
		{
			name:     "valid uuid",
			uuid:     "74978d88-ddf2-4773-8907-7deb641f32b8",
			wantErr:  "",
		},
		{
			name:     "valid uuid uppercase",
			uuid:     "74978D88-DDF2-4773-8907-7DEB641F32B8",
			wantErr:  "",
		},
		{
			name:     "invalid uuid too short",
			uuid:     "not-a-uuid",
			wantErr:  "backup.target_filesystem_uuid не соответствует формату UUID",
		},
		{
			name:     "invalid uuid wrong format",
			uuid:     "74978d88-ddf2-4773-8907-7deb641f32b8-extra",
			wantErr:  "backup.target_filesystem_uuid не соответствует формату UUID",
		},
		{
			name:     "invalid uuid not hex",
			uuid:     "gggggggg-ddf2-4773-8907-7deb641f32b8",
			wantErr:  "backup.target_filesystem_uuid не соответствует формату UUID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Backup.TargetFilesystemUUID = tt.uuid
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Expected no error, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error to contain %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestConfigValidate_PCIAddress(t *testing.T) {
	tests := []struct {
		name     string
		pci      string
		wantErr  string
	}{
		{
			name:     "empty pci is allowed",
			pci:      "",
			wantErr:  "",
		},
		{
			name:     "valid pci",
			pci:      "0000:00:14.0",
			wantErr:  "",
		},
		{
			name:     "valid pci uppercase",
			pci:      "0000:00:14.A",
			wantErr:  "",
		},
		{
			name:     "invalid pci too short",
			pci:      "00:14.0",
			wantErr:  "backup.target_xhci_pci не соответствует формату xxxx:xx:xx.x",
		},
		{
			name:     "invalid pci wrong separator",
			pci:      "0000-00-14.0",
			wantErr:  "backup.target_xhci_pci не соответствует формату xxxx:xx:xx.x",
		},
		{
			name:     "invalid pci missing dot",
			pci:      "0000:00:140",
			wantErr:  "backup.target_xhci_pci не соответствует формату xxxx:xx:xx.x",
		},
		{
			name:     "invalid pci not hex",
			pci:      "GGGG:00:14.0",
			wantErr:  "backup.target_xhci_pci не соответствует формату xxxx:xx:xx.x",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Backup.TargetXhciPCI = tt.pci
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Expected no error, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error to contain %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}
