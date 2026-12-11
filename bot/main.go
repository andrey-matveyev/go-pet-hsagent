package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	core "go-pet-hsagent/bot/core"
)

var (
	version   = "unknown" // Overwritten via -ldflags
	gitCommit = "unknown" // Overwritten via -ldflags
	buildDate = "unknown" // Overwritten via -ldflags
)

// slogLevel allows changing the log level at runtime via the --debug flag.
var slogLevel = new(slog.LevelVar)

func main() {
	debug := false
	for _, arg := range os.Args[1:] {
		if arg == "--debug" || arg == "-d" {
			debug = true
		}
	}

	// Support --version / -v flag
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("hsagent-bot version: %s (commit: %s, built at: %s)\n", version, gitCommit, buildDate)
		os.Exit(0)
	}

	// Initialize structured JSON logger (slog)
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel,
		AddSource: true,
	})
	if debug {
		slogLevel.Set(slog.LevelDebug)
	} else {
		slogLevel.Set(slog.LevelInfo)
	}
	slog.SetDefault(slog.New(handler))

	// Load configuration from environment variables
	cfg, err := core.LoadConfig()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	// 1. Создаем контекст, который отменится при SIGINT (Ctrl+C) или SIGTERM (docker stop)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize Telegram API
	bot, err := tgbotapi.NewBotAPI(cfg.TgBotToken)
	if err != nil {
		slog.Error("failed to init tg bot", "error", err)
		os.Exit(1)
	}
	slog.Info("Bot successfully authorized", "username", bot.Self.UserName)

	// Connect to gRPC Agent
	client, conn, err := core.InitGRPCClient(cfg.AgentAddr)
	if err != nil {
		slog.Error("did not connect to grpc agent", "error", err)
		os.Exit(1)
	}
	defer conn.Close()

	// Формируем сообщения о загрузке/выгрузке с текущим временем
	startupMsg := fmt.Sprintf("Bot loaded and ready.\n%s", time.Now().Format(time.RFC3339))

	shutdownMsg := func() string {
		return fmt.Sprintf("Bot is shutting down.\n%s", time.Now().Format(time.RFC3339))
	}

	// 🛡️ FAULT TOLERANCE: Передаем ctx первым аргументом
	shutdownDone := core.StartAlarmStream(ctx, client, bot, cfg.ChatID, startupMsg, shutdownMsg)

	// Start processing incoming Telegram chat commands
	core.StartTelegramBotLoop(ctx, client, bot, cfg.ChatID)

	// Ждем завершения цикла обновлений Telegram
	<-ctx.Done()

	// Ждем завершения всех операций выгрузки (отправка сообщения о выгрузке + сохранение очереди)
	<-shutdownDone

	// Небольшая задержка перед завершением процесса main для гарантии сброса файла очереди на диск
	time.Sleep(500 * time.Millisecond)
}
