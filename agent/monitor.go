package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

func (s *server) getBatteryInfo() (int, string, error) {
	capRaw, err := s.sysRunner.ReadFile("/sys/class/power_supply/BAT0/capacity")
	if err != nil {
		return 0, "", err
	}
	statRaw, err := s.sysRunner.ReadFile("/sys/class/power_supply/BAT0/status")
	if err != nil {
		return 0, "", err
	}
	capacity, _ := strconv.Atoi(strings.TrimSpace(string(capRaw)))
	status := strings.TrimSpace(string(statRaw))
	return capacity, status, nil
}

func (s *server) getCpuTemperature() (float64, error) {
	tempRaw, err := s.sysRunner.ReadFile("/sys/class/thermal/thermal_zone0/temp")
	if err != nil {
		return 0, err
	}
	tempMillidegrees, err := strconv.Atoi(strings.TrimSpace(string(tempRaw)))
	if err != nil {
		return 0, err
	}
	return float64(tempMillidegrees) / 1000.0, nil
}

type DiskStat struct {
	UsedGB   float64
	TotalGB  float64
	UsagePct float64 // процент использования
	FreePct  float64 // процент свободного места
}

func (s *server) getDiskStat(path string) (*DiskStat, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(path, &stat)
	if err != nil {
		return nil, err
	}
	all := stat.Blocks * uint64(stat.Bsize)
	free := stat.Bavail * uint64(stat.Bsize)
	if all == 0 {
		return nil, fmt.Errorf("disk size is 0")
	}
	freePct := (float64(free) / float64(all)) * 100.0
	usedPct := 100.0 - freePct
	gbFree := float64(free) / (1024 * 1024 * 1024)
	gbAll := float64(all) / (1024 * 1024 * 1024)
	gbUsed := gbAll - gbFree

	return &DiskStat{
		UsedGB:   gbUsed,
		TotalGB:  gbAll,
		UsagePct: usedPct,
		FreePct:  freePct,
	}, nil
}

func (s *server) monitorBatteryLoop(ctx context.Context) {
	for {
		interval := time.Duration(s.cfg.Monitoring.Battery) * time.Minute
		if interval <= 0 {
			interval = 5 * time.Minute
		}

		cap, stat, err := s.getBatteryInfo()
		if err == nil {
			s.mu.Lock()
			if s.lastCap == 0 {
				s.lastCap = cap
				s.lastStat = stat
			}

			// Оповещаем если заряд упал до 20% или 10%
			if (cap == 20 || cap == 10) && s.lastCap != cap {
				event := &pb.StreamEventsResponse{
					Type:    "battery",
					Message: fmt.Sprintf("Low battery: %d%% (%s)", cap, stat),
				}
				select {
				case s.eventChan <- event:
				case <-ctx.Done():
					s.mu.Unlock()
					return
				default:
					log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
				}
			}
			// Оповещаем при смене статуса подключения зарядки
			if stat != s.lastStat {
				mode := strings.ToLower(stat)
				msg := fmt.Sprintf("Battery - %s (%d%%)", mode, cap)
				event := &pb.StreamEventsResponse{Type: "battery", Message: msg}
				select {
				case s.eventChan <- event:
				case <-ctx.Done():
					s.mu.Unlock()
					return
				default:
					log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
				}
				s.lastStat = stat
			}

			s.lastCap = cap
			s.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *server) monitorCpuLoop(ctx context.Context) {
	for {
		interval := time.Duration(s.cfg.Monitoring.Cpu) * time.Minute
		if interval <= 0 {
			interval = 2 * time.Minute
		}

		temp, err := s.getCpuTemperature()
		if err == nil {
			s.mu.Lock()
			if temp > s.cfg.Limits.CpuMaxTemperature {
				if !s.cpuAlerted {
					event := &pb.StreamEventsResponse{
						Type:    "cpu",
						Message: fmt.Sprintf("CPU overheating! Temperature: %.1f°C (Threshold: %.1f°C)", temp, s.cfg.Limits.CpuMaxTemperature),
					}
					select {
					case s.eventChan <- event:
					case <-ctx.Done():
						s.mu.Unlock()
						return
					default:
						log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
					}
					s.cpuAlerted = true
				}
			} else {
				if s.cpuAlerted && temp < s.cfg.Limits.CpuMaxTemperature-5.0 {
					event := &pb.StreamEventsResponse{
						Type:    "cpu",
						Message: fmt.Sprintf("CPU temperature normal: %.1f°C", temp),
					}
					select {
					case s.eventChan <- event:
					case <-ctx.Done():
						s.mu.Unlock()
						return
					default:
						log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
					}
					s.cpuAlerted = false
				}
			}
			s.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *server) monitorRebootLoop(ctx context.Context) {
	for {
		interval := time.Duration(s.cfg.Monitoring.NeedReboot) * time.Minute
		if interval == 0 {
			interval = time.Hour
		}
		required := needsReboot()
		s.mu.Lock()
		if required && !s.rebootAlerted {
			event := &pb.StreamEventsResponse{
				Type:    "reboot_required",
				Message: "Server reboot required after system update.",
			}
			select {
			case s.eventChan <- event:
			case <-ctx.Done():
				s.mu.Unlock()
				return
			default:
				log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
			}
			s.rebootAlerted = true
		} else if !required && s.rebootAlerted {
			s.rebootAlerted = false
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func needsReboot() bool {
	_, err := os.Stat("/var/run/reboot-required")
	return err == nil
}

func (s *server) monitorDisksLoop(ctx context.Context) {
	if s.diskAlerted == nil {
		s.diskAlerted = make(map[string]bool)
	}

	for {
		interval := time.Duration(s.cfg.Monitoring.Disk) * time.Minute
		if interval <= 0 {
			interval = 10 * time.Minute
		}

		paths := map[string]string{
			"System SSD":      "/",
			"Immich Storages": s.cfg.Backup.SourceDirectory,
		}

		for name, path := range paths {
			disk, err := s.getDiskStat(path)
			if err == nil {
				s.mu.Lock()
				isAlerted := s.diskAlerted[name]
				if disk.FreePct < s.cfg.Limits.DiskMinFreePercent {
					if !isAlerted {
						event := &pb.StreamEventsResponse{
							Type:    "disk",
							Message: fmt.Sprintf("Low disk space on [%s] (%s): %.1f%% free", name, path, disk.FreePct),
						}
						select {
						case s.eventChan <- event:
						case <-ctx.Done():
							s.mu.Unlock()
							return
						default:
							log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
						}
						s.diskAlerted[name] = true
					}
				} else {
					if isAlerted && disk.FreePct > s.cfg.Limits.DiskMinFreePercent+5.0 {
						event := &pb.StreamEventsResponse{
							Type:    "disk",
							Message: fmt.Sprintf("Disk space [%s] restored: %.1f%% free", name, disk.FreePct),
						}
						select {
						case s.eventChan <- event:
						case <-ctx.Done():
							s.mu.Unlock()
							return
						default:
							log.Printf("⚠️ Событие %q (%q) необработано: нет активного читателя или канал полон", event.Type, event.Message)
						}
						s.diskAlerted[name] = false
					}
				}
				s.mu.Unlock()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
