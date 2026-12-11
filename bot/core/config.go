package core

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pb "go-pet-hsagent/proto/hsagent/v1"
)

// BotConfig holds all configuration for the Telegram bot, loaded from environment variables.
type BotConfig struct {
	TgBotToken string `envconfig:"TG_TOKEN" required:"true"`
	ChatID     int64  `envconfig:"TG_CHAT_ID" required:"true"`
	AgentAddr  string `envconfig:"AGENT_ADDR" default:"host.docker.internal:50051"`
}

// LoadConfig reads configuration from environment variables using envconfig.
func LoadConfig() (*BotConfig, error) {
	var cfg BotConfig
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, fmt.Errorf("failed to process env config: %w", err)
	}
	return &cfg, nil
}

// InitGRPCClient creates a gRPC client connection to the agent at the given address.
func InitGRPCClient(agentAddr string) (pb.MonitorServiceClient, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(agentAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to dial agent: %w", err)
	}

	client := pb.NewMonitorServiceClient(conn)
	return client, conn, nil
}
