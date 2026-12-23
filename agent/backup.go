package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

func (s *server) startSchedulerLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		now := time.Now()
		if strings.EqualFold(now.Weekday().String(), s.cfg.Load().Backup.ScheduleWeekday) && now.Format("15:04") == s.cfg.Load().Backup.ScheduleTime {
			go s.runBackupRoutine()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Minute):
			}
		} else {
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
	}
}

func (s *server) runBackupRoutine() {
	if cap, stat, err := s.getBatteryInfo(); err == nil && stat == "Discharging" {
		msg := fmt.Sprintf("Backup cancelled: server running on battery (%d%%, Discharging). Backup only runs on AC power.", cap)
		slog.Info(msg)
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: msg, Timestamp: time.Now().Format(time.RFC3339)}
		return
	}

	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: "Backup already running in another thread. New launch cancelled.", Timestamp: time.Now().Format(time.RFC3339)}
		return
	}
	s.isRunning = true
	s.mu.Unlock()

	globalCtx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()

	s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: "Backup started. Synchronizing storage to external drive...", Timestamp: time.Now().Format(time.RFC3339)}

	defer func() {
		s.mu.Lock()
		s.isRunning = false
		s.mu.Unlock()
	}()

	var logBuilder strings.Builder

	rawDev, err := s.sysRunner.RunCmdWithContext(globalCtx, "blkid", "-c", "/dev/null", "-U", s.cfg.Load().Backup.TargetFilesystemUUID)
	discDev := strings.TrimSpace(rawDev)

	if err != nil || discDev == "" || strings.Contains(discDev, "exit status") {
		logBuilder.WriteString("Disk not detected. Restarting USB 3.0 power (xhci_hcd)...\n")

		if _, err := s.setXHCIBind(s.cfg.Load().Backup.TargetXhciPCI, false, globalCtx); err != nil {
			slog.Warn("failed to unbind USB backup port", "pci", s.cfg.Load().Backup.TargetXhciPCI, "error", err)
		}

		select {
		case <-time.After(5 * time.Second):
		case <-globalCtx.Done():
			s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: "Error: Timeout while restarting USB port.", Timestamp: time.Now().Format(time.RFC3339)}
			return
		}

		if _, err := s.setXHCIBind(s.cfg.Load().Backup.TargetXhciPCI, true, globalCtx); err != nil {
			slog.Warn("failed to bind USB backup port", "pci", s.cfg.Load().Backup.TargetXhciPCI, "error", err)
		}

		select {
		case <-time.After(5 * time.Second):
		case <-globalCtx.Done():
			return
		}

		rawDev, err = s.sysRunner.RunCmdWithContext(globalCtx, "blkid", "-c", "/dev/null", "-U", s.cfg.Load().Backup.TargetFilesystemUUID)
		discDev = strings.TrimSpace(rawDev)
	}

	if err != nil || discDev == "" || strings.Contains(discDev, "exit status") {
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: "Backup error: External hard drive not found! Check USB cable.", Timestamp: time.Now().Format(time.RFC3339)}
		return
	}

	if _, err := s.sysRunner.RunCmdWithContext(globalCtx, "mkdir", "-p", s.cfg.Load().Backup.TargetMountPoint); err != nil {
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: fmt.Sprintf("Error creating mount point: %v", err), Timestamp: time.Now().Format(time.RFC3339)}
		return
	}

	mountCheck, err := s.sysRunner.RunCmdWithContext(globalCtx, "findmnt", "-M", s.cfg.Load().Backup.TargetMountPoint)
	if err != nil || strings.TrimSpace(mountCheck) == "" {
		_, err = s.sysRunner.RunCmdWithContext(globalCtx, "mount", discDev, s.cfg.Load().Backup.TargetMountPoint)
		if err != nil {
			s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: fmt.Sprintf("Error mounting: %v", err), Timestamp: time.Now().Format(time.RFC3339)}
			return
		}
	}

	realTargetDev, err := s.sysRunner.RunCmdWithContext(globalCtx, "findmnt", "-n", "-o", "SOURCE", "-M", s.cfg.Load().Backup.TargetMountPoint)
	if err != nil || !strings.Contains(strings.TrimSpace(realTargetDev), discDev) {
		s.eventChan <- &pb.StreamEventsResponse{
			Type:      "backup_status",
			Message:   "Critical error: Protection triggered. Folder does not point to USB drive! Backup blocked.",
			Timestamp: time.Now().Format(time.RFC3339),
		}
		return
	}

	logBuilder.WriteString("Starting rsync synchronization...\n")

	sourceDir := filepath.Clean(s.cfg.Load().Backup.SourceDirectory) + "/"
	targetDir := filepath.Clean(s.cfg.Load().Backup.TargetMountPoint) + "/"

	rsyncOut, rsyncErr := s.sysRunner.RunCmdWithContext(globalCtx, "rsync", "-aHAX", "--delete", sourceDir, targetDir)
	logBuilder.WriteString(rsyncOut + "\n")

	if rsyncErr != nil {
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: fmt.Sprintf("Error executing rsync (or timeout):\n%s", logBuilder.String()), Timestamp: time.Now().Format(time.RFC3339)}
	}

	_, _ = s.sysRunner.RunCmdWithContext(context.Background(), "umount", "-l", s.cfg.Load().Backup.TargetMountPoint)

	diskBase := getBaseDevice(discDev)
	if diskBase != "" {
		powerOffCtx, powerOffCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer powerOffCancel()

		_, _ = s.sysRunner.RunCmdWithContext(powerOffCtx, "udisksctl", "power-off", "-b", diskBase)
	}

	if rsyncErr == nil {
		s.eventChan <- &pb.StreamEventsResponse{Type: "backup_status", Message: "Backup completed successfully. External drive powered off.", Timestamp: time.Now().Format(time.RFC3339)}
	}
}
