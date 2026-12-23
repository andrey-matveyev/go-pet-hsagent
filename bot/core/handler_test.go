package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	pb "go-pet-hsagent/proto/hsagent/v1"

	"github.com/andrey-matveyev/go-library-queue/queue"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"google.golang.org/grpc"
)

// --- Mock TelegramSender ---

type MockTelegramSender struct {
	mu            sync.Mutex
	sentMessages  []tgbotapi.Chattable
	failNextCount int
}

func (m *MockTelegramSender) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.failNextCount > 0 {
		m.failNextCount--
		return tgbotapi.Message{}, fmt.Errorf("network error: connection refused")
	}

	m.sentMessages = append(m.sentMessages, c)
	return tgbotapi.Message{MessageID: len(m.sentMessages)}, nil
}

func (m *MockTelegramSender) GetSentMessages() []tgbotapi.Chattable {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]tgbotapi.Chattable{}, m.sentMessages...)
}

// --- Mock gRPC Client ---

type MockMonitorClient struct {
	pb.MonitorServiceClient
}

func (m *MockMonitorClient) GetSystemStatus(ctx context.Context, in *pb.GetSystemStatusRequest, opts ...grpc.CallOption) (*pb.GetSystemStatusResponse, error) {
	return &pb.GetSystemStatusResponse{
		BatteryCapacity: 95,
		BatteryStatus:   "Charging",
		CpuTemperature:  45.5,
		ServerModel:     "TestServer",
		Timestamp:       "2023-10-27T10:00:00Z",
		Disks: []*pb.DiskUsage{
			{Name: "SSD", UsedGb: 50, TotalGb: 100, UsagePct: 50},
			{Name: "HDD", UsedGb: 200, TotalGb: 500, UsagePct: 40},
		},
	}, nil
}

func (m *MockMonitorClient) TestSystems(ctx context.Context, in *pb.TestSystemsRequest, opts ...grpc.CallOption) (*pb.TestSystemsResponse, error) {
	return &pb.TestSystemsResponse{ResultMessage: "Test Passed!"}, nil
}

func (m *MockMonitorClient) TriggerBackup(ctx context.Context, in *pb.TriggerBackupRequest, opts ...grpc.CallOption) (*pb.TriggerBackupResponse, error) {
	return &pb.TriggerBackupResponse{ResultMessage: "Backup Triggered!"}, nil
}

func (m *MockMonitorClient) Reboot(ctx context.Context, in *pb.RebootRequest, opts ...grpc.CallOption) (*pb.RebootResponse, error) {
	return &pb.RebootResponse{ResultMessage: "Reboot initiated!"}, nil
}

func (m *MockMonitorClient) Shutdown(ctx context.Context, in *pb.ShutdownRequest, opts ...grpc.CallOption) (*pb.ShutdownResponse, error) {
	return &pb.ShutdownResponse{ResultMessage: "Shutdown initiated!"}, nil
}

func (m *MockMonitorClient) Update(ctx context.Context, in *pb.UpdateRequest, opts ...grpc.CallOption) (*pb.UpdateResponse, error) {
	return &pb.UpdateResponse{ResultMessage: "System update initiated!"}, nil
}

func (m *MockMonitorClient) Clean(ctx context.Context, in *pb.CleanRequest, opts ...grpc.CallOption) (*pb.CleanResponse, error) {
	return &pb.CleanResponse{ResultMessage: "System clean initiated!"}, nil
}

// --- 1. Тесты загрузки и сохранения очереди ---

func TestQueue_LoadAndSave(t *testing.T) {
	tmpDir := t.TempDir()
	originalPath := queueFilePath
	queueFilePath = filepath.Join(tmpDir, "test_queue.json")
	defer func() { queueFilePath = originalPath }()

	// Подготавливаем тестовые данные
	items := []QueueItem{
		{ChatID: 12345, Text: "Message 1"},
		{ChatID: 12345, Text: "Message 2"},
	}
	data, _ := json.Marshal(items)
	_ = os.WriteFile(queueFilePath, data, 0644)

	// Читаем в очередь
	q := queue.NewListQueue[QueueItem]()
	loadQueueFromFile(q)

	if q.Len() != 2 {
		t.Fatalf("Expected 2 items loaded from queue, got %d", q.Len())
	}

	// Файл должен быть удален после успешного чтения
	if _, err := os.Stat(queueFilePath); !os.IsNotExist(err) {
		t.Error("Expected queue file to be deleted after loading")
	}

	// Сохраняем с активным (застрявшим) сообщением pendingMsg
	pending := &QueueItem{ChatID: 12345, Text: "Pending Message"}
	saveQueueToFile(q, pending)

	// Проверяем сохраненный файл
	savedData, err := os.ReadFile(queueFilePath)
	if err != nil {
		t.Fatalf("Failed to read saved queue file: %v", err)
	}

	var savedItems []QueueItem
	_ = json.Unmarshal(savedData, &savedItems)

	if len(savedItems) != 3 {
		t.Fatalf("Expected 3 items saved (1 pending + 2 in queue), got %d", len(savedItems))
	}

	if savedItems[0].Text != "Pending Message" {
		t.Errorf("Expected pending message to be first, got '%s'", savedItems[0].Text)
	}
}

func TestQueue_CorruptedFileHandling(t *testing.T) {
	tmpDir := t.TempDir()
	originalPath := queueFilePath
	queueFilePath = filepath.Join(tmpDir, "corrupted_queue.json")
	defer func() { queueFilePath = originalPath }()

	// Записываем поврежденный JSON
	_ = os.WriteFile(queueFilePath, []byte("{invalid json content..."), 0644)

	q := queue.NewListQueue[QueueItem]()
	loadQueueFromFile(q)

	// Очередь должна остаться пустой
	if q.Len() != 0 {
		t.Errorf("Expected empty queue on corrupted file, got %d", q.Len())
	}

	// Исходный файл должен быть переименован
	files, _ := os.ReadDir(tmpDir)
	foundCorrupted := false
	for _, f := range files {
		if strings.Contains(f.Name(), ".corrupted_") {
			foundCorrupted = true
			break
		}
	}

	if !foundCorrupted {
		t.Error("Expected corrupted file to be renamed with .corrupted_ suffix")
	}
}

// --- 2. Тесты обработки команд ---

func TestHandleCommand_Status(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/status",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 7},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig, ok := sent[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("Expected tgbotapi.MessageConfig type")
	}

	if !strings.Contains(msgConfig.Text, "95%") || !strings.Contains(msgConfig.Text, "45.5°C") || !strings.Contains(msgConfig.Text, "2023-10-27T10:00:00Z") {
		t.Errorf("Command output missing expected agent metrics or timestamp: %s", msgConfig.Text)
	}
}

func TestHandleCommand_Backup(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/backup",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 7},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig := sent[0].(tgbotapi.MessageConfig)
	if !strings.Contains(msgConfig.Text, "Backup Triggered!") {
		t.Errorf("Unexpected backup command response: %s", msgConfig.Text)
	}
}

func TestHandleCommand_Shutdown(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/shutdown",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 9},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig, ok := sent[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("Expected tgbotapi.MessageConfig type")
	}

	if !strings.Contains(msgConfig.Text, "shutdown") {
		t.Errorf("Unexpected shutdown command response: %s", msgConfig.Text)
	}
	if msgConfig.ReplyMarkup == nil {
		t.Error("Expected inline keyboard for shutdown confirmation")
	}
}

func TestHandleCommand_Update(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/update",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 7},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig, ok := sent[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("Expected tgbotapi.MessageConfig type")
	}

	if !strings.Contains(msgConfig.Text, "update") {
		t.Errorf("Unexpected update command response: %s", msgConfig.Text)
	}
	if msgConfig.ReplyMarkup == nil {
		t.Error("Expected inline keyboard for update confirmation")
	}
}

func TestHandleCommand_Clean(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/clean",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 6},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig, ok := sent[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("Expected tgbotapi.MessageConfig type")
	}

	if !strings.Contains(msgConfig.Text, "clean") {
		t.Errorf("Unexpected clean command response: %s", msgConfig.Text)
	}
	if msgConfig.ReplyMarkup == nil {
		t.Error("Expected inline keyboard for clean confirmation")
	}
}

func TestHandleCommand_Version(t *testing.T) {
	mockBot := &MockTelegramSender{}
	mockClient := &MockMonitorClient{}

	msg := &tgbotapi.Message{
		Text: "/version",
		Chat: &tgbotapi.Chat{ID: 12345},
		Entities: []tgbotapi.MessageEntity{
			{Type: "bot_command", Offset: 0, Length: 8},
		},
	}

	HandleCommand(context.Background(), mockClient, mockBot, 12345, "1.0.0", "abc1234", "2024-01-01T00:00:00Z", msg)

	sent := mockBot.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("Expected 1 response message, got %d", len(sent))
	}

	msgConfig, ok := sent[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("Expected tgbotapi.MessageConfig type")
	}

	if !strings.Contains(msgConfig.Text, "1.0.0") {
		t.Errorf("Expected bot version 1.0.0 in response: %s", msgConfig.Text)
	}
	if !strings.Contains(msgConfig.Text, "1.2.3") {
		t.Errorf("Expected agent version 1.2.3 in response: %s", msgConfig.Text)
	}
}
