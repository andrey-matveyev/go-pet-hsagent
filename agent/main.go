package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"

	"github.com/BurntSushi/toml"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

var (
	version   = "unknown" // Переопределяется через -ldflags
	gitCommit = "unknown" // Переопределяется через -ldflags
	buildDate = "unknown" // Переопределяется через -ldflags
)

func main() {
	// Поддержка аргумента --version / -v
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("hsagent version: %s (commit: %s, built at: %s)\n", version, gitCommit, buildDate)
		os.Exit(0)
	}

	var cfg config
	// Ищем config.toml в текущей рабочей папке, откуда запускают бинарник
	if _, err := toml.DecodeFile("config.toml", &cfg); err != nil {
		log.Fatalf("❌ Критическая ошибка: не удалось прочитать config.toml: %v", err)
	}

	if err := cfg.Validate(); err != nil {
		log.Fatalf("❌ Критическая ошибка валидации конфига: %v", err)
	}

	lis, err := net.Listen("tcp", cfg.Listener.ListenAddress)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	kaep := keepalive.EnforcementPolicy{MinTime: 5 * time.Second, PermitWithoutStream: true}
	kasp := keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 5 * time.Second}
	s := grpc.NewServer(grpc.KeepaliveEnforcementPolicy(kaep), grpc.KeepaliveParams(kasp))
	srv := &server{
		cfg:         &cfg,
		eventChan:   make(chan *pb.StreamEventsResponse, 20),
		diskAlerted: make(map[string]bool),
		sysRunner:   &DefaultSystemRunner{}, // Передаем дефолтную реализацию
	}
	pb.RegisterMonitorServiceServer(s, srv)

	gCtx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	if _, err := srv.setXHCIBind(srv.cfg.Backup.TargetXhciPCI, false, gCtx); err != nil {
		log.Printf("⚠️ Не удалось отключить USB порт бэкапа (PCI %s): %v", srv.cfg.Backup.TargetXhciPCI, err)
	} else {
		log.Printf("✅ USB порт бэкапа (PCI %s) отключён. Останется выключенным до повторного включения.", srv.cfg.Backup.TargetXhciPCI)
	}

	// Контекст с уведомлением о сигналах ОС для graceful shutdown (SIGTERM / SIGINT)
	shutdownCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// Группа ожидания для корректного завершения всех фоновых циклов мониторинга
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.monitorBatteryLoop(shutdownCtx)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.monitorCpuLoop(shutdownCtx)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.monitorDisksLoop(shutdownCtx)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.monitorRebootLoop(shutdownCtx)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.startSchedulerLoop(shutdownCtx)
	}()

	// Запуск gRPC сервера в отдельной горутине, чтобы не блокировать основной поток
	go func() {
		log.Printf("🚀 Системный gRPC Агент успешно запущен на %s", cfg.Listener.ListenAddress)
		if err := s.Serve(lis); err != nil {
			log.Printf("gRPC сервер остановлен: %v", err)
		}
	}()

	// Блокируем основной поток до получения сигнала завершения
	<-shutdownCtx.Done()
	log.Printf("🛑 Получен сигнал завершения, начинается graceful shutdown...")

	// 1. Остановка приёма новых gRPC соединений (в обработке остаются уже принятые запросы)
	s.GracefulStop()
	log.Println("✅ gRPC сервер остановлен (GracefulStop)")

	// 2. Ожидание завершения выполняющегося бэкапа (с таймаутом, чтобы не зависать надолго)
	backupShutdownTimeout := 30 * time.Second
	deadline := time.Now().Add(backupShutdownTimeout)
	for time.Now().Before(deadline) {
		srv.mu.Lock()
		running := srv.isRunning
		srv.mu.Unlock()
		if !running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	srv.mu.Lock()
	if srv.isRunning {
		log.Printf("⚠️ Бэкап всё ещё выполняется после таймаута %v, продолжаем завершение", backupShutdownTimeout)
	} else {
		log.Println("✅ Бэкап завершён (или не был запущен)")
	}
	srv.mu.Unlock()

	// 3. Ожидаем завершения всех циклов мониторинга, чтобы никто не пытался писать в eventChan
	wg.Wait()
	log.Println("✅ Все циклы мониторинга остановлены")

	// 4. Закрываем eventChan, чтобы разблокировать StreamEvents-горутины (бот)
	close(srv.eventChan)
	log.Println("✅ eventChan закрыт")

	log.Println("✅ Graceful shutdown завершён")
}
