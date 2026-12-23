package main

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-pet-hsagent/internal/system"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

type server struct {
	pb.UnimplementedMonitorServiceServer
	cfg          *atomic.Pointer[config]
	eventChan    chan *pb.StreamEventsResponse
	agentCtx     context.Context // отменяется при остановке агента для завершения StreamEvents
	mu           sync.Mutex
	isRunning    bool
	sysRunner    SystemRunner
	cpuReader    system.CPUStatReader
	memReader    system.MemInfoReader
	uptimeReader system.UptimeReader
	diskDetector system.DiskTypeDetector
	dmiReader    system.DMIReader
}

// GetSystemStatus возвращает текущий статус системы (батарея, CPU, диск, память, аптайм и т.д.)
func (s *server) GetSystemStatus(ctx context.Context, in *pb.GetSystemStatusRequest) (*pb.GetSystemStatusResponse, error) {
	bCap, bStat, _ := s.getBatteryInfo()
	cpuTemp, _ := s.getCpuTemperature()
	sysDisk, _ := s.getDiskStat("/")
	storageDisk, _ := s.getDiskStat(s.cfg.Load().Backup.SourceDirectory)

	disks := []*pb.DiskUsage{}
	if sysDisk != nil {
		disks = append(disks, &pb.DiskUsage{
			Name:     s.diskDetector.DetectDiskType("/"),
			UsedGb:   sysDisk.UsedGB,
			TotalGb:  sysDisk.TotalGB,
			UsagePct: sysDisk.UsagePct,
		})
	}
	if storageDisk != nil {
		disks = append(disks, &pb.DiskUsage{
			Name:     s.diskDetector.DetectDiskType(s.cfg.Load().Backup.SourceDirectory),
			UsedGb:   storageDisk.UsedGB,
			TotalGb:  storageDisk.TotalGB,
			UsagePct: storageDisk.UsagePct,
		})
	}

	uptime, _ := s.uptimeReader.ReadUptime()
	cpuUsages, _ := s.cpuReader.ReadCPUUsage()

	cpuUsagePb := make([]*pb.CPUUsage, 0, len(cpuUsages))
	for _, cu := range cpuUsages {
		cpuUsagePb = append(cpuUsagePb, &pb.CPUUsage{
			CoreId:   cu.CoreID,
			UsagePct: cu.Usage,
		})
	}

	memInfo, _ := s.memReader.ReadMemInfo()
	var ramPb, swapPb *pb.MemoryInfo
	if memInfo != nil {
		ramPb = &pb.MemoryInfo{
			TotalBytes: memInfo.TotalRAMBytes,
			UsedBytes:  memInfo.UsedRAMBytes,
			UsagePct:   memInfo.RAMUsagePct,
		}
		swapPb = &pb.MemoryInfo{
			TotalBytes: memInfo.TotalSwapBytes,
			UsedBytes:  memInfo.UsedSwapBytes,
			UsagePct:   memInfo.SwapUsagePct,
		}
	}

	return &pb.GetSystemStatusResponse{
		BatteryCapacity: int32(bCap),
		BatteryStatus:   bStat,
		CpuTemperature:  cpuTemp,
		Timestamp:       time.Now().Format(time.RFC3339),
		Disks:           disks,
		Ram:             ramPb,
		Swap:            swapPb,
		CpuUsage:        cpuUsagePb,
		Uptime:          uptime,
		ServerModel:     s.dmiReader.ReadServerModel(),
		RebootRequired:  needsReboot(),
		Version:         version,
		GitCommit:       gitCommit,
		BuildDate:       buildDate,
	}, nil
}

// StreamEvents стримит события мониторинга в подключённый gRPC-поток.
// Примечание: реализована поддержка одного клиента (single-client).
// Все подключенные боты читают из одной общей eventChan.
// При отключении бота старые события остаются в буфере до закрытия канала.
func (s *server) StreamEvents(in *pb.StreamEventsRequest, stream pb.MonitorService_StreamEventsServer) error {
	slog.Info("bot connected to gRPC event stream", "trace_id", traceIDFromCtx(stream.Context()))
	for {
		select {
		case <-stream.Context().Done():
			slog.Info("client disconnected from event stream, ending goroutine", "trace_id", traceIDFromCtx(stream.Context()))
			return nil
		case <-s.agentCtx.Done():
			slog.Info("agent shutting down, ending event stream", "trace_id", traceIDFromCtx(stream.Context()))
			return nil
		case event, ok := <-s.eventChan:
			if !ok {
				return nil
			}
			if err := stream.Send(event); err != nil {
				slog.Error("failed to send event to bot", "trace_id", traceIDFromCtx(stream.Context()), "error", err)
				return err
			}
		}
	}
}

// TestSystems отправляет тестовое событие в стрим (команда /test)
func (s *server) TestSystems(ctx context.Context, in *pb.TestSystemsRequest) (*pb.TestSystemsResponse, error) {
	slog.Info("running system test", "trace_id", traceIDFromCtx(ctx))
	event := &pb.StreamEventsResponse{
		Type:      "test",
		Message:   "Test notification: gRPC event stream is working correctly!",
		Timestamp: time.Now().Format(time.RFC3339),
	}
	select {
	case s.eventChan <- event:
	case <-ctx.Done():
		slog.Warn("event unhandled: context cancelled", "trace_id", traceIDFromCtx(ctx), "type", event.Type, "message", event.Message)
		return &pb.TestSystemsResponse{ResultMessage: "context cancelled"}, ctx.Err()
	default:
		slog.Warn("event unhandled: no active reader or channel full", "trace_id", traceIDFromCtx(ctx), "type", event.Type, "message", event.Message)
	}
	return &pb.TestSystemsResponse{
		ResultMessage: "Test event successfully sent to stream.",
	}, nil
}

// TriggerBackup запускает бэкап по команде из Telegram (команда /backup)
func (s *server) TriggerBackup(ctx context.Context, in *pb.TriggerBackupRequest) (*pb.TriggerBackupResponse, error) {
	slog.Info("trigger backup command received from Telegram", "trace_id", traceIDFromCtx(ctx))

	if cap, stat, err := s.getBatteryInfo(); err == nil && stat == "Discharging" {
		msg := fmt.Sprintf("Backup cancelled: server running on battery (%d%%, Discharging). Backup only runs on AC power.", cap)
		slog.Info(msg, "trace_id", traceIDFromCtx(ctx))
		return &pb.TriggerBackupResponse{ResultMessage: msg}, nil
	}

	go s.runBackupRoutine()
	return &pb.TriggerBackupResponse{}, nil
}

// setXHCIBind привязывает/отвязывает xHCI PCI-устройство (включение/выключение питания USB-порта)
func (s *server) setXHCIBind(pciAddr string, bind bool, ctx context.Context) (string, error) {
	action := "bind"
	if !bind {
		action = "unbind"
	}
	pciAddr = strings.TrimSpace(pciAddr)
	if pciAddr == "" {
		return "", fmt.Errorf("xHCI PCI address is empty")
	}
	cmd := fmt.Sprintf("echo '%s' > /sys/bus/pci/drivers/xhci_hcd/%s", pciAddr, action)
	return s.sysRunner.RunCmdWithContext(ctx, "sh", "-c", cmd)
}

// Shutdown выключает сервер (команда /shutdown)
func (s *server) Shutdown(ctx context.Context, in *pb.ShutdownRequest) (*pb.ShutdownResponse, error) {
	slog.Info("shutdown command received from Telegram", "trace_id", traceIDFromCtx(ctx))

	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return &pb.ShutdownResponse{
			ResultMessage: "Shutdown cancelled: backup is currently running. Please try again later.",
		}, nil
	}
	s.mu.Unlock()

	go func() {
		out, err := s.sysRunner.RunCmdWithContext(context.Background(), "/sbin/shutdown", "-h", "now", "Shutdown requested via Telegram Bot")
		if err != nil {
			slog.Error("shutdown error", "trace_id", traceIDFromCtx(ctx), "error", err, "output", out)
		} else {
			slog.Info("shutdown started", "trace_id", traceIDFromCtx(ctx), "output", out)
		}
	}()
	return &pb.ShutdownResponse{
		ResultMessage: "Server shutdown initiated immediately.",
	}, nil
}

// Reboot инициирует перезагрузку сервера (команда /reboot)
func (s *server) Reboot(ctx context.Context, in *pb.RebootRequest) (*pb.RebootResponse, error) {
	slog.Info("reboot command received from Telegram", "trace_id", traceIDFromCtx(ctx))

	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return &pb.RebootResponse{
			ResultMessage: "Reboot cancelled: backup is currently running. Please try again later.",
		}, nil
	}
	s.mu.Unlock()

	go func() {
		out, err := s.sysRunner.RunCmdWithContext(context.Background(), "/sbin/shutdown", "-r", "now", "Reboot requested via Telegram Bot")
		if err != nil {
			slog.Error("reboot error", "trace_id", traceIDFromCtx(ctx), "error", err, "output", out)
		} else {
			slog.Info("reboot started", "trace_id", traceIDFromCtx(ctx), "output", out)
		}
	}()
	return &pb.RebootResponse{
		ResultMessage: "Server reboot initiated immediately.",
	}, nil
}

// Update обновляет систему (команда /update)
func (s *server) Update(ctx context.Context, in *pb.UpdateRequest) (*pb.UpdateResponse, error) {
	slog.Info("update command received from Telegram", "trace_id", traceIDFromCtx(ctx))

	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return &pb.UpdateResponse{
			ResultMessage: "Update cancelled: backup is currently running. Please try again later.",
		}, nil
	}
	s.mu.Unlock()

	traceID := traceIDFromCtx(ctx)

	go func() {
		out, err := s.sysRunner.RunCmdWithContext(context.Background(), "sh", "-c", "apt-get update && apt-get upgrade -y")
		if err != nil {
			slog.Error("update error", "trace_id", traceID, "error", err, "output", out)
			event := &pb.StreamEventsResponse{
				Type:    "update",
				Message: fmt.Sprintf("System update failed:\n%s", out),
			}
			sendEvent(s, event, traceID, "update error")
		} else {
			slog.Info("update completed", "trace_id", traceID, "output", out)
			summary := extractAptSummary(out)
			msg := "System update completed successfully."
			if summary != "" {
				msg += fmt.Sprintf("\n%s", summary)
			}
			event := &pb.StreamEventsResponse{
				Type:    "update",
				Message: msg,
			}
			sendEvent(s, event, traceID, "update success")
		}
	}()
	return &pb.UpdateResponse{
		ResultMessage: "System update initiated.",
	}, nil
}

// Clean удаляет неиспользуемые пакеты и очищает кэш (команда /clean)
func (s *server) Clean(ctx context.Context, in *pb.CleanRequest) (*pb.CleanResponse, error) {
	slog.Info("clean command received from Telegram", "trace_id", traceIDFromCtx(ctx))

	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return &pb.CleanResponse{
			ResultMessage: "Clean cancelled: backup is currently running. Please try again later.",
		}, nil
	}
	s.mu.Unlock()

	go func() {
		out, err := s.sysRunner.RunCmdWithContext(context.Background(), "sh", "-c", "apt-get autoremove -y && apt-get clean")
		if err != nil {
			slog.Error("clean error", "trace_id", traceIDFromCtx(ctx), "error", err, "output", out)
			event := &pb.StreamEventsResponse{
				Type:    "clean",
				Message: fmt.Sprintf("System clean failed:\n%s", out),
			}
			sendEvent(s, event, traceIDFromCtx(ctx), "clean error")
		} else {
			slog.Info("clean completed", "trace_id", traceIDFromCtx(ctx), "output", out)
			summary := extractAptSummary(out)
			msg := "System clean completed successfully."
			if summary != "" {
				msg += fmt.Sprintf("\n%s", summary)
			}
			event := &pb.StreamEventsResponse{
				Type:    "clean",
				Message: msg,
			}
			sendEvent(s, event, traceIDFromCtx(ctx), "clean success")
		}
	}()
	return &pb.CleanResponse{
		ResultMessage: "System clean initiated.",
	}, nil
}

// extractAptSummary извлекает итоговую строку из вывода apt (например, "0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.").
// Если сводка не найдена, возвращает пустую строку.
func extractAptSummary(out string) string {
	re := regexp.MustCompile(`\d+ upgraded, \d+ newly installed, \d+ to remove and \d+ not upgraded\.?`)
	return re.FindString(out)
}

// sendEvent отправляет событие в eventChan с блокировкой и таймаутом.
// Если канал переполнен, ждёт до 10 секунд, чтобы не потерять важное
// уведомление (например, о завершении обновления или очистки).
func sendEvent(s *server, event *pb.StreamEventsResponse, traceID string, label string) {
	select {
	case s.eventChan <- event:
	case <-time.After(10 * time.Second):
		slog.Warn("event send timed out: event channel full", "trace_id", traceID, "label", label)
	case <-s.agentCtx.Done():
		slog.Warn("event send cancelled: agent shutting down", "trace_id", traceID, "label", label)
	}
}
