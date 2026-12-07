package main

import (
	"context"
	"os"
	"os/exec"
	"syscall"

	"go-pet-hsagent/internal/system"
)

// SystemRunner абстракция для выполнения системных функций (чтение файлов, запуск команд)
type SystemRunner interface {
	ReadFile(filename string) ([]byte, error)
	RunCmdWithContext(ctx context.Context, name string, arg ...string) (string, error)
	Statfs(path string) (*syscall.Statfs_t, error)
}

// DefaultSystemRunner дефолтная реализация SystemRunner через os/exec и os.ReadFile
type DefaultSystemRunner struct{}

func (d *DefaultSystemRunner) ReadFile(filename string) ([]byte, error) {
	return os.ReadFile(filename)
}

func (d *DefaultSystemRunner) RunCmdWithContext(ctx context.Context, name string, arg ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, arg...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (d *DefaultSystemRunner) Statfs(path string) (*syscall.Statfs_t, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(path, &stat)
	return &stat, err
}

// getBaseDevice aliases system.ExtractBaseDevice for backward compatibility with backup.go
func getBaseDevice(device string) string {
	return system.ExtractBaseDevice(device)
}
