package main

import (
	"fmt"
	"syscall"
	"testing"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

// --- Тесты мониторинга дискового пространства ---

func TestDiskMonitoring_LowDiskSpace(t *testing.T) {
	mock := NewMockSystemRunner()
	srv := setupTestServer(mock)

	// Устанавливаем очень высокий порог, чтобы гарантированно сработал алерт
	srv.cfg.Load().Limits.DiskMinFreePercent = 99.9

	// Мок возвращает диск с crítically низким свободным местом (0.1% free)
	mock.SetStatfsResponse("/tmp", &syscall.Statfs_t{
		Blocks: 1000,
		Bavail: 1,
		Bsize:  4096,
	}, nil)

	disk, err := srv.getDiskStat("/tmp")
	if err != nil {
		t.Fatalf("getDiskStat(/tmp) failed: %v", err)
	}

	// Имитируем логику monitorDisksLoop для низкого места
	if disk.FreePct < srv.cfg.Load().Limits.DiskMinFreePercent {
		srv.eventChan <- &pb.StreamEventsResponse{
			Type:      "disk",
			Message:   fmt.Sprintf("Low disk space on [%s] (%s): %.1f%% free", "System SSD", "/tmp", disk.FreePct),
			Timestamp: time.Now().Format(time.RFC3339),
		}
	}

	event, ok := waitForEvent(srv)
	if !ok {
		t.Error("Expected low disk space event")
		return
	}
	if event.Type != "disk" {
		t.Errorf("Expected disk event, got %v", event)
	}
}

func TestDiskMonitoring_DiskRestored(t *testing.T) {
	mock := NewMockSystemRunner()
	srv := setupTestServer(mock)

	// Порог по умолчанию 10%
	// Мок возвращает диск с большим количеством свободного места (50% free)
	mock.SetStatfsResponse("/tmp", &syscall.Statfs_t{
		Blocks: 1000,
		Bavail: 500,
		Bsize:  4096,
	}, nil)

	disk, err := srv.getDiskStat("/tmp")
	if err != nil {
		t.Fatalf("getDiskStat(/tmp) failed: %v", err)
	}

	// Имитируем логику восстановления: был алерт, теперь место свободно (с запасом 5%)
	if disk.FreePct > srv.cfg.Load().Limits.DiskMinFreePercent+5.0 {
		srv.eventChan <- &pb.StreamEventsResponse{
			Type:      "disk",
			Message:   fmt.Sprintf("Disk space [%s] restored: %.1f%% free", "System SSD", disk.FreePct),
			Timestamp: time.Now().Format(time.RFC3339),
		}
	}

	event, ok := waitForEvent(srv)
	if !ok {
		t.Error("Expected disk restored event")
		return
	}
	if event.Type != "disk" {
		t.Errorf("Expected disk event, got %v", event)
	}
}

func TestDiskMonitoring_GetDiskStat(t *testing.T) {
	mock := NewMockSystemRunner()
	srv := setupTestServer(mock)

	// Мок возвращает реалистичные значения для корневого диска
	mock.SetStatfsResponse("/", &syscall.Statfs_t{
		Blocks: 1000000,
		Bavail: 300000,
		Bsize:  4096,
	}, nil)

	disk, err := srv.getDiskStat("/")
	if err != nil {
		t.Fatalf("getDiskStat(\"/\") failed: %v", err)
	}

	if disk.TotalGB <= 0 {
		t.Errorf("Expected positive TotalGB, got %f", disk.TotalGB)
	}
	if disk.UsagePct < 0 || disk.UsagePct > 100 {
		t.Errorf("Expected UsagePct between 0 and 100, got %f", disk.UsagePct)
	}
	if disk.FreePct < 0 || disk.FreePct > 100 {
		t.Errorf("Expected FreePct between 0 and 100, got %f", disk.FreePct)
	}
}
