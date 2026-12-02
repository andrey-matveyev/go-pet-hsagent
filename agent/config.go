package main

import (
	"fmt"
	"regexp"
)

type config struct {
	Listener struct {
		ListenAddress string `toml:"listen_address"`
	} `toml:"listener"`
	Backup struct {
		SourceDirectory      string `toml:"source_directory"`
		TargetFilesystemUUID string `toml:"target_filesystem_uuid"`
		TargetMountPoint     string `toml:"target_mount_point"`
		TargetXhciPCI        string `toml:"target_xhci_pci"`
		ScheduleWeekday      string `toml:"schedule_weekday"`
		ScheduleTime         string `toml:"schedule_time"`
	} `toml:"backup"`
	Monitoring struct {
		Battery    int     `toml:"battery"`
		Cpu        int     `toml:"cpu"`
		Disk       int     `toml:"disk"`
		NeedReboot int     `toml:"need_reboot"`
	} `toml:"monitoring"`
	Limits struct {
		CpuMaxTemperature   float64 `toml:"cpu_max_temperature"`
		DiskMinFreePercent  float64 `toml:"disk_min_free_percent"`
	} `toml:"limits"`
}

var (
	uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	pciRegex  = regexp.MustCompile(`^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-9a-fA-F]$`)
)

// Validate проверяет все критические поля конфига агента.
// Возвращает понятную ошибку при первом же невалидном значении.
func (c *config) Validate() error {
	if c.Backup.SourceDirectory == "" {
		return fmt.Errorf("backup.source_directory не может быть пустым")
	}
	if c.Backup.TargetMountPoint == "" {
		return fmt.Errorf("backup.target_mount_point не может быть пустым")
	}
	if c.Monitoring.Battery <= 0 {
		return fmt.Errorf("monitoring.battery должен быть больше 0, got %d", c.Monitoring.Battery)
	}
	if c.Monitoring.Cpu <= 0 {
		return fmt.Errorf("monitoring.cpu должен быть больше 0, got %d", c.Monitoring.Cpu)
	}
	if c.Monitoring.Disk <= 0 {
		return fmt.Errorf("monitoring.disk должен быть больше 0, got %d", c.Monitoring.Disk)
	}
	if c.Monitoring.NeedReboot <= 0 {
		return fmt.Errorf("monitoring.need_reboot должен быть больше 0, got %d", c.Monitoring.NeedReboot)
	}
	if c.Limits.DiskMinFreePercent < 0 || c.Limits.DiskMinFreePercent > 100 {
		return fmt.Errorf("limits.disk_min_free_percent должен быть в диапазоне 0-100, got %f", c.Limits.DiskMinFreePercent)
	}
	if c.Limits.CpuMaxTemperature < 0 || c.Limits.CpuMaxTemperature > 150 {
		return fmt.Errorf("limits.cpu_max_temperature должен быть в диапазоне 0-150, got %f", c.Limits.CpuMaxTemperature)
	}
	if c.Backup.TargetFilesystemUUID != "" && !uuidRegex.MatchString(c.Backup.TargetFilesystemUUID) {
		return fmt.Errorf("backup.target_filesystem_uuid не соответствует формату UUID: %s", c.Backup.TargetFilesystemUUID)
	}
	if c.Backup.TargetXhciPCI != "" && !pciRegex.MatchString(c.Backup.TargetXhciPCI) {
		return fmt.Errorf("backup.target_xhci_pci не соответствует формату xxxx:xx:xx.x: %s", c.Backup.TargetXhciPCI)
	}
	return nil
}
