package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	pb "go-pet-hsagent/proto/hsagent/v1"

	"github.com/andrey-matveyev/go-library-queue/queue"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// TelegramSender — интерфейс-обертка над tgbotapi.BotAPI для удобного мокинга в тестах
type TelegramSender interface {
	Send(c tgbotapi.Chattable) (tgbotapi.Message, error)
}

// Переменная вместо константы позволяет менять путь к файлу очереди в юнит-тестах
var queueFilePath = "queue_backup.json"

// QueueItem используется для сериализации/десериализации сообщений очереди в JSON
type QueueItem struct {
	ChatID    int64  `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
}

// sendTextMessage отправляет текстовое сообщение в Telegram с ParseMode Markdown
func sendTextMessage(bot TelegramSender, chatID int64, text string) error {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"
	_, err := bot.Send(msg)
	return err
}

// withTimestamp добавляет временную метку в конец сообщения (аналогично ответу на /status)
func withTimestamp(text string) string {
	return fmt.Sprintf("%s\n%s", text, time.Now().Format(time.RFC3339))
}

// handleCallbackQuery обрабатывает нажатия инлайн-кнопок (подтверждение/отмена перезагрузки)
func HandleCallbackQuery(ctx context.Context, client pb.MonitorServiceClient, bot TelegramSender, cq *tgbotapi.CallbackQuery) {
	// Убираем "часики" с кнопки
	callback := tgbotapi.NewCallback(cq.ID, "")
	if _, err := bot.Send(callback); err != nil {
		slog.Warn("failed to answer callback query", "error", err)
	}

	// Делаем кнопки неактивными (удаляем инлайн-клавиатуру с оригинального сообщения),
	// чтобы старые сообщения нельзя было случайно нажать повторно.
	removeInlineKeyboard(bot, cq.Message.Chat.ID, cq.Message.MessageID)

	switch cq.Data {
	case "reboot_confirm":
		_, err := client.Reboot(ctx, &pb.RebootRequest{})
		if err != nil {
			slog.Error("gRPC reboot error", "error", err)
			msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp(fmt.Sprintf("Error initiating reboot: %v", err)))
			msg.ParseMode = "Markdown"
			if _, sendErr := bot.Send(msg); sendErr != nil {
				slog.Warn("failed to send reboot error response", "error", sendErr)
			}
			return
		}

		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Server reboot initiated."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send reboot confirmation response", "error", err)
		}

	case "reboot_cancel":
		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Reboot cancelled."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send reboot cancellation response", "error", err)
		}

	case "shutdown_confirm":
		_, err := client.Shutdown(ctx, &pb.ShutdownRequest{})
		if err != nil {
			slog.Error("gRPC shutdown error", "error", err)
			msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp(fmt.Sprintf("Error initiating shutdown: %v", err)))
			msg.ParseMode = "Markdown"
			if _, sendErr := bot.Send(msg); sendErr != nil {
				slog.Warn("failed to send shutdown error response", "error", sendErr)
			}
			return
		}

		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Server shutdown initiated."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send shutdown confirmation response", "error", err)
		}

	case "shutdown_cancel":
		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Shutdown cancelled."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send shutdown cancellation response", "error", err)
		}

	case "update_confirm":
		_, err := client.Update(ctx, &pb.UpdateRequest{})
		if err != nil {
			slog.Error("gRPC update error", "error", err)
			msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp(fmt.Sprintf("Error initiating update: %v", err)))
			msg.ParseMode = "Markdown"
			if _, sendErr := bot.Send(msg); sendErr != nil {
				slog.Warn("failed to send update error response", "error", sendErr)
			}
			return
		}

		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("System update initiated."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send update confirmation response", "error", err)
		}

	case "update_cancel":
		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Update cancelled."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send update cancellation response", "error", err)
		}

	case "clean_confirm":
		_, err := client.Clean(ctx, &pb.CleanRequest{})
		if err != nil {
			slog.Error("gRPC clean error", "error", err)
			msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp(fmt.Sprintf("Error initiating clean: %v", err)))
			msg.ParseMode = "Markdown"
			if _, sendErr := bot.Send(msg); sendErr != nil {
				slog.Warn("failed to send clean error response", "error", sendErr)
			}
			return
		}

		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("System clean initiated."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send clean confirmation response", "error", err)
		}

	case "clean_cancel":
		msg := tgbotapi.NewMessage(cq.Message.Chat.ID, withTimestamp("Clean cancelled."))
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			slog.Warn("failed to send clean cancellation response", "error", err)
		}

	default:
		slog.Warn("unknown callback data", "data", cq.Data)
	}
}

// startAlarmStream принимает интерфейс TelegramSender вместо жесткой зависимости от *tgbotapi.BotAPI
// startupMsg — сообщение о запуске бота (отправляется перед обработкой очереди)
// shutdownMsg — функция, возвращающая сообщение о выгрузке бота (вызывается в момент остановки)
// Возвращает канал, который закрывается после завершения всех операций выгрузки
// (отправка сообщения о выгрузке и сохранение очереди на диск).
func StartAlarmStream(ctx context.Context, client pb.MonitorServiceClient, bot TelegramSender, chatID int64, startupMsg string, shutdownMsg func() string) <-chan struct{} {
	listQueue := queue.NewListQueue[QueueItem]()

	// 1. ЗАГРУЗКА ИЗ ФАЙЛА (при старте)
	loadQueueFromFile(listQueue)

	// 1.1. СООБЩЕНИЕ О ЗАГРУЗКЕ БОТА (первым делом, до обработки очереди)
	if startupMsg != "" {
		if err := sendTextMessage(bot, chatID, startupMsg); err != nil {
			slog.Warn("failed to send startup message, queuing", "error", err)
			listQueue.Push(QueueItem{ChatID: chatID, Text: startupMsg, ParseMode: "Markdown"})
		}
	}

	inpChan := make(chan QueueItem, 100)
	outChan := queue.AddQueue(ctx, listQueue, inpChan)

	// Канал для передачи не отправленного текущего сообщения назад при завершении
	pendingMsgChan := make(chan *QueueItem, 1)

	// 2. Worker Goroutine: Отправка сообщений в Telegram
	go func() {
		defer close(pendingMsgChan)
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-outChan:
				if !ok {
					return
				}

				// Фиксируем текущее отправляемое сообщение
				currentMsg := item
				sent := false
				for !sent {
					select {
					case <-ctx.Done():
						// Контекст отменен во время ожидания/повтора отправки
						pendingMsgChan <- &currentMsg
						return
					default:
					}

					msg := tgbotapi.NewMessage(currentMsg.ChatID, currentMsg.Text)
					if currentMsg.ParseMode != "" {
						msg.ParseMode = currentMsg.ParseMode
					}

					if _, err := bot.Send(msg); err != nil {
						slog.Warn("failed to send Telegram message, retrying in 3s", "error", err)
						select {
						case <-time.After(3 * time.Second):
						case <-ctx.Done():
							pendingMsgChan <- &currentMsg
							return
						}
						continue
					}
					sent = true
				}
			}
		}
	}()

	// 3. gRPC Stream Listener Goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			if err := processStream(ctx, client, inpChan, chatID); err != nil {
				slog.Warn("stream connection issue, reconnecting in 5s", "error", err)
			}

			select {
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
				return
			}
		}
	}()

	// 4. СОХРАНЕНИЕ НА ДИСК (при остановке приложения)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)

		<-ctx.Done()

		// 4.1. СООБЩЕНИЕ О ВЫГРУЗКЕ БОТА (перед сохранением очереди)
		if shutdownMsg != nil {
			msg := shutdownMsg()
			if msg != "" {
				if err := sendTextMessage(bot, chatID, msg); err != nil {
					slog.Warn("failed to send shutdown message, queuing", "error", err)
					listQueue.Push(QueueItem{ChatID: chatID, Text: msg, ParseMode: "Markdown"})
				}
			}
		}

		// Ждем завершения воркера и забираем неотправленное сообщение (если оно было)
		var pendingMsg *QueueItem
		if msg, ok := <-pendingMsgChan; ok {
			pendingMsg = msg
		}
		saveQueueToFile(listQueue, pendingMsg)
	}()

	return shutdownDone
}

func loadQueueFromFile(q queue.Queue[QueueItem]) {
	if _, err := os.Stat(queueFilePath); os.IsNotExist(err) {
		return
	}

	data, err := os.ReadFile(queueFilePath)
	if err != nil {
		slog.Warn("failed to read queue backup file", "error", err)
		handleCorruptedFile(queueFilePath, "read error")
		return
	}

	if len(data) == 0 {
		// Пустой файл просто удаляем
		_ = os.Remove(queueFilePath)
		return
	}

	err = queue.Import(q, data, func(b []byte) ([]QueueItem, error) {
		var items []QueueItem
		err := json.Unmarshal(b, &items)
		return items, err
	})

	if err != nil {
		slog.Error("failed to import queue backup file (corrupted data)", "error", err)
		handleCorruptedFile(queueFilePath, "unmarshal error")
		return
	}

	slog.Info("restored pending messages from disk queue", "count", q.Len())

	// Удаляем успешно прочитанный файл
	if err := os.Remove(queueFilePath); err != nil {
		slog.Warn("could not remove processed queue backup file", "error", err)
	}
}

// handleCorruptedFile переименовывает битый файл, чтобы он не мешал работе и был доступен для анализа
func handleCorruptedFile(filePath string, reason string) {
	corruptedPath := fmt.Sprintf("%s.corrupted_%d", filePath, time.Now().Unix())
	if err := os.Rename(filePath, corruptedPath); err != nil {
		slog.Error("failed to rename corrupted queue file", "from", filePath, "to", corruptedPath, "error", err)
		return
	}
	slog.Warn("corrupted queue backup file renamed for analysis", "path", corruptedPath, "reason", reason)
}

func saveQueueToFile(q queue.Queue[QueueItem], pendingMsg *QueueItem) {
	// Собираем неотправленные элементы
	var remainingItems []QueueItem

	// Если воркер не успел отправить текущее сообщение, ставим его ПЕРВЫМ в очередь
	if pendingMsg != nil {
		remainingItems = append(remainingItems, *pendingMsg)
	}

	// Экспортируем остальные элементы из структуры очереди с помощью queue.Export
	exportedData, err := queue.Export(q, func(items []QueueItem) ([]byte, error) {
		return json.Marshal(items)
	})

	if err != nil {
		slog.Error("failed to export queue", "error", err)
		return
	}

	var queueItems []QueueItem
	if len(exportedData) > 0 {
		_ = json.Unmarshal(exportedData, &queueItems)
	}

	// Объединяем текущее неотправленное сообщение и остальные элементы очереди
	remainingItems = append(remainingItems, queueItems...)

	if len(remainingItems) == 0 {
		return
	}

	finalData, err := json.MarshalIndent(remainingItems, "", "  ")
	if err != nil {
		slog.Error("failed to marshal remaining queue items", "error", err)
		return
	}

	dir := filepath.Dir(queueFilePath)
	if dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}

	tmpPath := queueFilePath + ".tmp"
	if err := os.WriteFile(tmpPath, finalData, 0644); err != nil {
		slog.Error("failed to write queue to temp file", "error", err)
		return
	}

	if err := os.Rename(tmpPath, queueFilePath); err != nil {
		_ = os.WriteFile(queueFilePath, finalData, 0644)
	}

	slog.Info("saved unsent messages to disk", "count", len(remainingItems), "path", queueFilePath)
}

func processStream(ctx context.Context, client pb.MonitorServiceClient, inpChan chan<- QueueItem, chatID int64) error {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	slog.Info("attempting to connect to gRPC alarm stream")
	stream, err := client.StreamEvents(streamCtx, &pb.StreamEventsRequest{})
	if err != nil {
		return fmt.Errorf("failed to open stream: %w", err)
	}

	slog.Info("permanent gRPC notification stream established")
	for {
		event, err := stream.Recv()
		if err != nil {
			return fmt.Errorf("stream read error: %w", err)
		}

		ts := event.Timestamp
		if ts == "" {
			ts = time.Now().Format(time.RFC3339)
		}
		inpChan <- QueueItem{
			ChatID: chatID,
			Text:   fmt.Sprintf("%s\n%s", event.Message, ts),
		}
	}
}

func StartTelegramBotLoop(ctx context.Context, client pb.MonitorServiceClient, bot TelegramSender, chatID int64, botVersion string, botGitCommit string, botBuildDate string) {
	// Если передана реальная структура tgbotapi.BotAPI, включаем получение апдейтов
	if realBot, ok := bot.(*tgbotapi.BotAPI); ok {
		u := tgbotapi.NewUpdate(0)
		u.Timeout = 60

		updates := realBot.GetUpdatesChan(u)
		defer realBot.StopReceivingUpdates()

		slog.Info("Telegram bot update loop started listening")

		for {
			select {
			case <-ctx.Done():
				slog.Info("stopping Telegram bot update loop")
				return

			case update, ok := <-updates:
				if !ok {
					slog.Warn("Telegram updates channel closed")
					return
				}

				// Обработка нажатий инлайн-кнопок (CallbackQuery)
				if update.CallbackQuery != nil {
					if update.CallbackQuery.Message == nil {
						slog.Warn("CallbackQuery without message", "data", update.CallbackQuery.Data)
						continue
					}
					if update.CallbackQuery.Message.Chat.ID != chatID {
						slog.Warn("unauthorized callback attempt", "chatID", update.CallbackQuery.Message.Chat.ID, "data", update.CallbackQuery.Data)

						continue
					}
					HandleCallbackQuery(ctx, client, bot, update.CallbackQuery)
					continue
				}

				if update.Message == nil {
					continue
				}

				if update.Message.Chat.ID != chatID {
					slog.Warn("unauthorized access attempt", "chatID", update.Message.Chat.ID, "text", update.Message.Text)

					continue
				}

				HandleCommand(ctx, client, bot, chatID, botVersion, botGitCommit, botBuildDate, update.Message)
			}
		}
	}
}

func HandleCommand(parentCtx context.Context, client pb.MonitorServiceClient, bot TelegramSender, chatID int64, botVersion string, botGitCommit string, botBuildDate string, msg *tgbotapi.Message) {
	if chatID != 0 && (msg.Chat == nil || msg.Chat.ID != chatID) {
		chatIDVal := int64(0)
		if msg.Chat != nil {
			chatIDVal = msg.Chat.ID
		}
		slog.Warn("unauthorized access attempt", "chatID", chatIDVal, "text", msg.Text)
		return
	}
	reqCtx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
	defer cancel()

	var text string

	switch msg.Command() {
	case "status":
		res, err := client.GetSystemStatus(reqCtx, &pb.GetSystemStatusRequest{})
		if err != nil {
			slog.Warn("GetSystemStatus RPC error", "error", err)
			text = "Failed to fetch data from Agent. Please check if the agent binary is running."
		} else {
			var uptimeLine string
			if res.Uptime != "" {
				uptimeLine = fmt.Sprintf("• Uptime: %s", res.Uptime)
			}

			batteryLine := fmt.Sprintf("• Battery: %d%% (%s)", res.BatteryCapacity, res.BatteryStatus)

			var rebootLine string
			if res.RebootRequired {
				rebootLine = "• Reboot required: YES"
			} else {
				rebootLine = "• Reboot required: NO"
			}

			// Find overall CPU usage and temperature
			var overallCpuUsage float64
			var coreUsages []float64
			for _, cu := range res.CpuUsage {
				if cu.CoreId == "Overall" {
					overallCpuUsage = cu.UsagePct
				} else {
					coreUsages = append(coreUsages, cu.UsagePct)
				}
			}
			cpuLine := fmt.Sprintf("• Overall (%%): %.1f (%.1f°C)", overallCpuUsage, res.CpuTemperature)
			coresLine := fmt.Sprintf("• Cores (%%): [ %s ]", formatCoreUsages(coreUsages))

			var ramLine, swapLine string
			if res.Ram != nil {
				ramLine = fmt.Sprintf("• RAM (GB): %.1f / %.1f (%.1f%%)", res.Ram.UsedBytes/(1024*1024*1024), res.Ram.TotalBytes/(1024*1024*1024), res.Ram.UsagePct)
			}
			if res.Swap != nil {
				swapLine = fmt.Sprintf("• Swap (GB): %.1f / %.1f (%.1f%%)", res.Swap.UsedBytes/(1024*1024*1024), res.Swap.TotalBytes/(1024*1024*1024), res.Swap.UsagePct)
			}

			var diskLines []string
			for _, d := range res.Disks {
				diskLines = append(diskLines, fmt.Sprintf("• %s (GB): %.0f / %.0f (%.1f%%)", d.Name, d.UsedGb, d.TotalGb, d.UsagePct))
			}

			text = fmt.Sprintf("%s Server Status::\n%s\n%s\n%s\n\nCPU Usage:\n%s\n%s\n\nMemory Usage:\n%s\n%s\n\nDisk Usage:\n%s\n\n%s",
				res.ServerModel, uptimeLine, batteryLine, rebootLine, cpuLine, coresLine, ramLine, swapLine, strings.Join(diskLines, "\n"), res.Timestamp)
		}
	case "test":
		res, err := client.TestSystems(reqCtx, &pb.TestSystemsRequest{})
		if err != nil {
			slog.Warn("TestSystems RPC error", "error", err)
			text = "gRPC error while invoking self-test."
		} else {
			text = withTimestamp(res.ResultMessage)
		}
	case "backup":
		res, err := client.TriggerBackup(reqCtx, &pb.TriggerBackupRequest{})
		if err != nil {
			slog.Warn("TriggerBackup RPC error", "error", err)
			text = "gRPC error while triggering backup."
		} else if res.ResultMessage != "" {
			text = withTimestamp(res.ResultMessage)
		}

	case "reboot":
		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Yes", "reboot_confirm"),
				tgbotapi.NewInlineKeyboardButtonData("No", "reboot_cancel"),
			),
		)
		rebootMsg := tgbotapi.NewMessage(chatID, withTimestamp("Are you sure you want to reboot the server?"))
		rebootMsg.ReplyMarkup = keyboard
		rebootMsg.ParseMode = "Markdown"
		if _, err := bot.Send(rebootMsg); err != nil {
			slog.Warn("failed to send reboot confirmation", "error", err)
		}
		return

	case "shutdown":
		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Yes", "shutdown_confirm"),
				tgbotapi.NewInlineKeyboardButtonData("No", "shutdown_cancel"),
			),
		)
		shutdownMsg := tgbotapi.NewMessage(chatID, withTimestamp("Are you sure you want to shutdown the server?"))
		shutdownMsg.ReplyMarkup = keyboard
		shutdownMsg.ParseMode = "Markdown"
		if _, err := bot.Send(shutdownMsg); err != nil {
			slog.Warn("failed to send shutdown confirmation", "error", err)
		}
		return

	case "update":
		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Yes", "update_confirm"),
				tgbotapi.NewInlineKeyboardButtonData("No", "update_cancel"),
			),
		)
		updateMsg := tgbotapi.NewMessage(chatID, withTimestamp("Are you sure you want to update the system?"))
		updateMsg.ReplyMarkup = keyboard
		updateMsg.ParseMode = "Markdown"
		if _, err := bot.Send(updateMsg); err != nil {
			slog.Warn("failed to send update confirmation", "error", err)
		}
		return

	case "clean":
		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Yes", "clean_confirm"),
				tgbotapi.NewInlineKeyboardButtonData("No", "clean_cancel"),
			),
		)
		cleanMsg := tgbotapi.NewMessage(chatID, withTimestamp("Are you sure you want to clean the system (remove unused packages and clear apt cache)?"))
		cleanMsg.ReplyMarkup = keyboard
		cleanMsg.ParseMode = "Markdown"
		if _, err := bot.Send(cleanMsg); err != nil {
			slog.Warn("failed to send clean confirmation", "error", err)
		}
		return

	case "version":
		res, err := client.GetSystemStatus(reqCtx, &pb.GetSystemStatusRequest{})
		if err != nil {
			slog.Warn("GetSystemStatus RPC error for /version", "error", err)
			text = "Failed to fetch agent version. Please check if the agent binary is running."
		} else {
			agentVersion := res.Version
			if agentVersion == "" {
				agentVersion = "unknown"
			}
			text = withTimestamp(fmt.Sprintf("*Bot version:* %s\n• commit: %s\n• built: %s\n*Agent version:* %s\n• commit: %s\n• built: %s", botVersion, botGitCommit, botBuildDate, agentVersion, res.GitCommit, res.BuildDate))
		}

	case "help":
		text = "**Supported commands:**\n\n" +
			"/status — Get battery status, CPU temperature, CPU usage per core, memory, disk usage, and uptime\n" +
			"/test — Run forced system self-test\n" +
			"/backup — Trigger forced storage backup\n" +
			"/reboot — Reboot the server (requires confirmation)\n" +
			"/shutdown — Shutdown the server (requires confirmation)\n" +
			"/update — Update the system (requires confirmation)\n" +
			"/clean — Remove unused packages and clean apt cache (requires confirmation)\n" +
			"/version — Show bot and agent versions\n" +
			"/help — Show this help message\n"

	default:
		text = "**Unknown command.**\n\n" +
			"**Supported commands:**\n" +
			"/status — Get battery status, CPU temperature, CPU usage per core, memory, and disk usage\n" +
			"/test — Run forced system self-test\n" +
			"/backup — Trigger forced storage backup\n" +
			"/reboot — Reboot the server (requires confirmation)\n" +
			"/shutdown — Shutdown the server (requires confirmation)\n" +
			"/update — Update the system (requires confirmation)\n" +
			"/clean — Remove unused packages and clean apt cache (requires confirmation)\n" +
			"/version — Show bot and agent versions\n" +
			"/help — Show this help message\n"
	}

	if text != "" {
		replyMsg := tgbotapi.NewMessage(chatID, text)
		replyMsg.ParseMode = "Markdown"
		if _, err := bot.Send(replyMsg); err != nil {
			slog.Warn("failed to send Telegram response", "error", err)
		}
	}
}

// removeInlineKeyboard удаляет инлайн-клавиатуру с сообщения,
// делая кнопки неактивными (disabled). Используется после подтверждения
// или отмены деструктивной команды, чтобы старые сообщения нельзя было
// нажать повторно.
func removeInlineKeyboard(bot TelegramSender, chatID int64, messageID int) {
	edit := tgbotapi.NewEditMessageReplyMarkup(chatID, messageID, tgbotapi.InlineKeyboardMarkup{
		InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{},
	})
	if _, err := bot.Send(edit); err != nil {
		slog.Warn("failed to remove inline keyboard", "error", err, "chatID", chatID, "messageID", messageID)
	}
}

// formatCoreUsages formats a slice of CPU core usage values as a string like "[ 15 / 8 / 20 / 5 ]"
func formatCoreUsages(usages []float64) string {
	if len(usages) == 0 {
		return ""
	}
	parts := make([]string, len(usages))
	for i, u := range usages {
		parts[i] = fmt.Sprintf("%.0f", u)
	}
	return strings.Join(parts, " / ")
}
