package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"go-pet-hsagent/internal/system"

	pb "go-pet-hsagent/proto/hsagent/v1"
)

// MockSystemRunner симулирует системные вызовы и чтение файлов
type MockSystemRunner struct {
	mu              sync.Mutex
	files           map[string]string
	cmdResponses    map[string]string
	cmdErrors       map[string]error
	executedCmds    []string
	statfsResponses map[string]*syscall.Statfs_t
	statfsErrors    map[string]error
}

func NewMockSystemRunner() *MockSystemRunner {
	return &MockSystemRunner{
		files:           make(map[string]string),
		cmdResponses:    make(map[string]string),
		cmdErrors:       make(map[string]error),
		statfsResponses: make(map[string]*syscall.Statfs_t),
		statfsErrors:    make(map[string]error),
	}
}

func (m *MockSystemRunner) ReadFile(filename string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	content, ok := m.files[filename]
	if !ok {
		return nil, errors.New("file not found")
	}
	return []byte(content), nil
}

func (m *MockSystemRunner) RunCmdWithContext(ctx context.Context, name string, arg ...string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cmdKey := name
	if len(arg) > 0 {
		cmdKey = name + " " + arg[0]
	}
	m.executedCmds = append(m.executedCmds, cmdKey)

	if err, ok := m.cmdErrors[cmdKey]; ok && err != nil {
		return m.cmdResponses[cmdKey], err
	}
	return m.cmdResponses[cmdKey], nil
}

func (m *MockSystemRunner) Statfs(path string) (*syscall.Statfs_t, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err, ok := m.statfsErrors[path]; ok {
		return m.statfsResponses[path], err
	}
	return m.statfsResponses[path], nil
}

func (m *MockSystemRunner) SetStatfsResponse(path string, stat *syscall.Statfs_t, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statfsResponses[path] = stat
	m.statfsErrors[path] = err
}

// setupTestServer создаёт сервер с тестовой конфигурацией и переданным моком.
func setupTestServer(mock *MockSystemRunner) *server {
	cfg := &config{}
	cfg.Listener.ListenAddress = "0.0.0.0:50051"
	cfg.Monitoring.Battery = 1
	cfg.Monitoring.Cpu = 1
	cfg.Limits.CpuMaxTemperature = 70.0
	cfg.Monitoring.Disk = 1
	cfg.Limits.DiskMinFreePercent = 10.0

	cfg.Backup.TargetFilesystemUUID = "test-uuid-1234"
	cfg.Backup.SourceDirectory = "/tmp/source"
	cfg.Backup.TargetMountPoint = "/tmp/target"
	cfg.Backup.TargetXhciPCI = "0000:00:14.0"
	cfg.Backup.ScheduleTime = "03:00"

	cfgPtr := new(atomic.Pointer[config])
	cfgPtr.Store(cfg)

	return &server{
		cfg:          cfgPtr,
		eventChan:    make(chan *pb.StreamEventsResponse, 100),
		sysRunner:    mock,
		cpuReader:    &system.LinuxCPUStatReader{},
		memReader:    &system.LinuxMemInfoReader{},
		uptimeReader: &system.LinuxUptimeReader{},
		diskDetector: &system.LinuxDiskTypeDetector{},
		dmiReader:    &system.LinuxDMIReader{},
	}
}

// waitForEvent ожидает событие из eventChan в течение 100 мс.
func waitForEvent(srv *server) (*pb.StreamEventsResponse, bool) {
	select {
	case event := <-srv.eventChan:
		return event, true
	case <-time.After(100 * time.Millisecond):
		return nil, false
	}
}
