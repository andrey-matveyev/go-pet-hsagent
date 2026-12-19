package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"go-pet-hsagent/internal/system"

	pb "go-pet-hsagent/proto/hsagent/v1"

	"github.com/BurntSushi/toml"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

// slogLevel allows changing the log level at runtime via the --debug flag.
var slogLevel = new(slog.LevelVar)

var (
	version   = "unknown" // Переопределяется через -ldflags
	gitCommit = "unknown" // Переопределяется через -ldflags
	buildDate = "unknown" // Переопределяется через -ldflags
)

func main() {
	debug := false
	for _, arg := range os.Args[1:] {
		if arg == "--debug" || arg == "-d" {
			debug = true
		}
	}

	// Поддержка аргумента --version / -v
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("hsagent version: %s (commit: %s, built at: %s)\n", version, gitCommit, buildDate)
		os.Exit(0)
	}

	// Initialize structured JSON logger (slog)
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     slogLevel,
		AddSource: true,
	})
	if debug {
		slogLevel.Set(slog.LevelDebug)
	} else {
		slogLevel.Set(slog.LevelInfo)
	}
	slog.SetDefault(slog.New(handler))

	var cfg config
	// Ищем config.toml в текущей рабочей папке, откуда запускают бинарник
	if _, err := toml.DecodeFile("config.toml", &cfg); err != nil {
		slog.Error("failed to read config.toml", "error", err)
		os.Exit(1)
	}

	if err := cfg.Validate(); err != nil {
		slog.Error("config validation failed", "error", err)
		os.Exit(1)
	}

	lis, err := net.Listen("tcp", cfg.Listener.ListenAddress)
	if err != nil {
		slog.Error("failed to listen", "address", cfg.Listener.ListenAddress, "error", err)
		os.Exit(1)
	}
	kaep := keepalive.EnforcementPolicy{MinTime: 5 * time.Second, PermitWithoutStream: true}
	kasp := keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 5 * time.Second}
	s := grpc.NewServer(
		grpc.KeepaliveEnforcementPolicy(kaep),
		grpc.KeepaliveParams(kasp),
		grpc.ChainUnaryInterceptor(traceIDUnaryInterceptor),
		grpc.ChainStreamInterceptor(traceIDStreamInterceptor),
	)
	cfgPtr := new(atomic.Pointer[config])
	cfgPtr.Store(&cfg)

	// Контекст для отмены всех потоков, связанных с agent (StreamEvents и т.д.)
	agentCtx, agentCancel := context.WithCancel(context.Background())

	srv := &server{
		cfg:          cfgPtr,
		eventChan:    make(chan *pb.StreamEventsResponse, 100),
		agentCtx:     agentCtx,
		sysRunner:    &DefaultSystemRunner{}, // Передаем дефолтную реализацию
		cpuReader:    &system.LinuxCPUStatReader{},
		memReader:    &system.LinuxMemInfoReader{},
		uptimeReader: &system.LinuxUptimeReader{},
		diskDetector: &system.LinuxDiskTypeDetector{},
		dmiReader:    &system.LinuxDMIReader{},
	}
	pb.RegisterMonitorServiceServer(s, srv)

	// Контекст с уведомлением о сигналах ОС для graceful shutdown (SIGTERM / SIGINT)
	shutdownCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// Группа ожидания для корректного завершения всех фоновых циклов мониторинга
	var wg sync.WaitGroup

	monitorTasks := []MonitorTask{
		&BatteryTask{s: srv},
		&CPUTask{s: srv},
		&DiskTask{s: srv, diskAlerted: make(map[string]bool)},
		&RebootTask{s: srv},
	}

	for _, task := range monitorTasks {
		task := task
		wg.Add(1)
		go func() {
			defer wg.Done()
			runMonitorLoop(shutdownCtx, srv, task)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		srv.startSchedulerLoop(shutdownCtx)
	}()

	// Запуск gRPC сервера в отдельной горутине, чтобы не блокировать основной поток
	go func() {
		slog.Info("gRPC agent started", "address", cfg.Listener.ListenAddress)
		if err := s.Serve(lis); err != nil {
			slog.Error("gRPC server stopped", "error", err)
		}
	}()

	// SIGHUP handler: reload config.toml on signal and atomically swap the config pointer.
	sighupChan := make(chan os.Signal, 1)
	signal.Notify(sighupChan, syscall.SIGHUP)
	go func() {
		for {
			select {
			case <-shutdownCtx.Done():
				signal.Stop(sighupChan)
				return
			case <-sighupChan:
				var newCfg config
				if _, err := toml.DecodeFile("config.toml", &newCfg); err != nil {
					slog.Error("failed to reload config.toml", "error", err)
					continue
				}
				if err := newCfg.Validate(); err != nil {
					slog.Error("config validation failed on reload", "error", err)
					continue
				}
				srv.cfg.Store(&newCfg)
				slog.Info("config reloaded successfully via SIGHUP")
			}
		}
	}()

	// Отключение питания USB-порта бэкапа выполняется в фоне с повторными попытками,
	// чтобы временная недоступность USB-контроллера не блокировала запуск агента.
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go func() {
			<-shutdownCtx.Done()
			cancel()
		}()

		const maxAttempts = 5
		var backoff time.Duration = 2 * time.Second

		for attempt := 1; attempt <= maxAttempts; attempt++ {
			if _, err := srv.setXHCIBind(srv.cfg.Load().Backup.TargetXhciPCI, false, ctx); err != nil {
				slog.Warn("failed to unbind USB backup port",
					"pci", srv.cfg.Load().Backup.TargetXhciPCI,
					"attempt", attempt,
					"max_attempts", maxAttempts,
					"error", err,
				)
				if attempt == maxAttempts {
					slog.Warn("USB backup port could not be unbound after max attempts; continuing without it",
						"pci", srv.cfg.Load().Backup.TargetXhciPCI)
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}
				backoff *= 2
				continue
			}
			slog.Info("USB backup port unbound", "pci", srv.cfg.Load().Backup.TargetXhciPCI)
			return
		}
	}()

	// Блокируем основной поток до получения сигнала завершения
	<-shutdownCtx.Done()
	slog.Info("shutdown signal received, starting graceful shutdown")

	// 1. Сигнализируем всем StreamEvents-горутинам завершиться через отмену контекста
	agentCancel()
	slog.Info("shutdown signal sent to event streams")

	// 2. Остановка gRPC сервера с таймаутом. Если GracefulStop не уложится,
	//    форсируем остановку через Stop().
	gracefulDone := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(gracefulDone)
	}()
	select {
	case <-gracefulDone:
		slog.Info("gRPC server stopped (GracefulStop)")
	case <-time.After(10 * time.Second):
		slog.Warn("gRPC GracefulStop timed out, forcing stop")
		s.Stop()
		select {
		case <-gracefulDone:
			slog.Info("gRPC server stopped after Stop()")
		case <-time.After(5 * time.Second):
			slog.Warn("gRPC server did not stop after Stop()")
		}
	}

	// 3. Ожидаем завершения всех циклов мониторинга с таймаутом
	wgDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(wgDone)
	}()
	select {
	case <-wgDone:
		slog.Info("all monitoring loops stopped")
	case <-time.After(10 * time.Second):
		slog.Warn("monitoring loops did not stop in time")
	}

	slog.Info("graceful shutdown completed")
}

// traceIDCtxKey is a context key for trace_id propagation.
type traceIDCtxKey struct{}

// traceIDUnaryInterceptor is a gRPC unary interceptor that extracts or generates a trace_id
// and propagates it through the context for structured logging.
func traceIDUnaryInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	traceID := extractOrGenerateTraceID(ctx)
	ctx = context.WithValue(ctx, traceIDCtxKey{}, traceID)
	return handler(ctx, req)
}

// traceIDStreamInterceptor is a gRPC stream interceptor that extracts or generates a trace_id
// and propagates it through the context for structured logging.
func traceIDStreamInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	wrapped := grpcServerStream{ServerStream: ss}
	wrapped.ctx = context.WithValue(ss.Context(), traceIDCtxKey{}, extractOrGenerateTraceID(ss.Context()))
	return handler(srv, wrapped)
}

// grpcServerStream wraps grpc.ServerStream to override the Context method.
type grpcServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s grpcServerStream) Context() context.Context { return s.ctx }

// extractOrGenerateTraceID extracts trace_id from gRPC metadata or generates a new one.
func extractOrGenerateTraceID(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if ids := md.Get("trace_id"); len(ids) > 0 && ids[0] != "" {
			return ids[0]
		}
	}
	return generateTraceID()
}

// generateTraceID generates a simple trace ID.
func generateTraceID() string {
	return fmt.Sprintf("trace-%d", time.Now().UnixNano())
}

// traceIDFromCtx returns the trace_id stored in the context, or an empty string.
func traceIDFromCtx(ctx context.Context) string {
	if v, ok := ctx.Value(traceIDCtxKey{}).(string); ok {
		return v
	}
	return ""
}
