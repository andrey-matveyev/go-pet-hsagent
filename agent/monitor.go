package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

// MonitorTask defines a single monitoring check that is run periodically
// by the generic runMonitorLoop scheduler.
type MonitorTask interface {
	// Name returns a unique identifier for the task (used as event type).
	Name() string
	// Interval returns how often Check should be invoked.
	Interval() time.Duration
	// Check performs one monitoring check. Returns alerted=true when an event
	// should be sent (only on state transitions), along with the message.
	Check(ctx context.Context) (alerted bool, message string, err error)
	// Hysteresis returns the recovery hysteresis threshold (0 for edge-triggered tasks).
	Hysteresis() float64
}

// runMonitorLoop is a generic scheduler that runs a MonitorTask on its interval,
// handles the alert state machine, and sends events to the event channel.
func runMonitorLoop(ctx context.Context, s *server, task MonitorTask) {
	interval := task.Interval()
	if interval <= 0 {
		interval = time.Minute
	}

	for {
		alerted, message, err := task.Check(ctx)
		if err != nil {
			slog.Warn("monitor check failed", "task", task.Name(), "error", err)
		}

		if alerted {
			event := &pb.StreamEventsResponse{
				Type:      task.Name(),
				Message:   message,
				Timestamp: time.Now().Format(time.RFC3339),
			}
			select {
			case s.eventChan <- event:
			case <-ctx.Done():
				return
			default:
				slog.Warn("event unhandled: no active reader or channel full", "type", event.Type, "message", event.Message)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// --- Battery Task ---

type BatteryTask struct {
	s        *server
	lastCap  int
	lastStat string
}

func (t *BatteryTask) Name() string { return "battery" }

func (t *BatteryTask) Interval() time.Duration {
	interval := time.Duration(t.s.cfg.Load().Monitoring.Battery) * time.Minute
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	return interval
}

func (t *BatteryTask) Hysteresis() float64 { return 0 }

func (t *BatteryTask) Check(ctx context.Context) (bool, string, error) {
	cap, stat, err := t.s.getBatteryInfo()
	if err != nil {
		return false, "", err
	}

	// Initialize on first call
	if t.lastCap == 0 {
		t.lastCap = cap
		t.lastStat = stat
		return false, "", nil
	}

	// Low battery at 20% or 10% (edge trigger on change)
	if (cap == 20 || cap == 10) && cap != t.lastCap {
		return true, fmt.Sprintf("Low battery: %d%% (%s)", cap, stat), nil
	}

	// Status change
	if stat != t.lastStat {
		t.lastStat = stat
		mode := strings.ToLower(stat)
		return true, fmt.Sprintf("Battery - %s (%d%%)", mode, cap), nil
	}

	t.lastCap = cap
	return false, "", nil
}

// --- CPU Task ---

type CPUTask struct {
	s       *server
	alerted bool
}

func (t *CPUTask) Name() string { return "cpu" }

func (t *CPUTask) Interval() time.Duration {
	interval := time.Duration(t.s.cfg.Load().Monitoring.Cpu) * time.Minute
	if interval <= 0 {
		interval = 2 * time.Minute
	}
	return interval
}

func (t *CPUTask) Hysteresis() float64 { return 5.0 }

func (t *CPUTask) Check(ctx context.Context) (bool, string, error) {
	temp, err := t.s.getCpuTemperature()
	if err != nil {
		return false, "", err
	}

	threshold := t.s.cfg.Load().Limits.CpuMaxTemperature

	if temp > threshold {
		if !t.alerted {
			t.alerted = true
			return true, fmt.Sprintf("CPU overheating! Temperature: %.1f°C (Threshold: %.1f°C)", temp, threshold), nil
		}
		return false, "", nil
	}

	if t.alerted && temp < threshold-t.Hysteresis() {
		t.alerted = false
		return true, fmt.Sprintf("CPU temperature normal: %.1f°C", temp), nil
	}

	return false, "", nil
}

// --- Disk Task ---

type DiskTask struct {
	s           *server
	diskAlerted map[string]bool
}

func (t *DiskTask) Name() string { return "disk" }

func (t *DiskTask) Interval() time.Duration {
	interval := time.Duration(t.s.cfg.Load().Monitoring.Disk) * time.Minute
	if interval <= 0 {
		interval = 10 * time.Minute
	}
	return interval
}

func (t *DiskTask) Hysteresis() float64 { return 5.0 }

func (t *DiskTask) Check(ctx context.Context) (bool, string, error) {
	paths := map[string]string{
		"System SSD":      "/",
		"Immich Storages": t.s.cfg.Load().Backup.SourceDirectory,
	}

	for name, path := range paths {
		disk, err := t.s.getDiskStat(path)
		if err != nil {
			continue
		}

		isAlerted := t.diskAlerted[name]
		if disk.FreePct < t.s.cfg.Load().Limits.DiskMinFreePercent {
			if !isAlerted {
				t.diskAlerted[name] = true
				return true, fmt.Sprintf("Low disk space on [%s] (%s): %.1f%% free", name, path, disk.FreePct), nil
			}
		} else {
			if isAlerted && disk.FreePct > t.s.cfg.Load().Limits.DiskMinFreePercent+t.Hysteresis() {
				t.diskAlerted[name] = false
				return true, fmt.Sprintf("Disk space [%s] restored: %.1f%% free", name, disk.FreePct), nil
			}
		}
	}

	return false, "", nil
}

// --- Reboot Task ---

type RebootTask struct {
	s       *server
	alerted bool
}

func (t *RebootTask) Name() string { return "reboot_required" }

func (t *RebootTask) Interval() time.Duration {
	interval := time.Duration(t.s.cfg.Load().Monitoring.NeedReboot) * time.Minute
	if interval == 0 {
		interval = time.Hour
	}
	return interval
}

func (t *RebootTask) Hysteresis() float64 { return 0 }

func (t *RebootTask) Check(ctx context.Context) (bool, string, error) {
	required := needsReboot()

	if required && !t.alerted {
		t.alerted = true
		return true, "Server reboot required after system update.", nil
	}

	if !required && t.alerted {
		t.alerted = false
	}

	return false, "", nil
}

// --- Helper functions (unchanged) ---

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
	stat, err := s.sysRunner.Statfs(path)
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

func needsReboot() bool {
	_, err := os.Stat("/var/run/reboot-required")
	return err == nil
}
