# HomeServerAgent

Home server monitoring system with a Telegram bot. The agent collects system metrics (battery, CPU temperature, core usage, RAM, swap, disks, uptime), and the bot lets you check status and control the server via Telegram commands. Communication between the bot and the agent is handled by gRPC.

## How it works (Telegram message examples)

Below are examples of how interacting with the bot looks in Telegram. Emojis are not used in messages — only text, numbers, and timestamps.

Command **/status**
```
HP ProBook 4740s Server Status:
• Uptime: 3h / 47m
• Battery: 100% (Full)
• Reboot required: NO

CPU Usage:
• Overall (%): 0.0 (45.0°C)
• Cores (%):  0 / 0 / 0 / 0 

Memory Usage:
• RAM (GB): 1.9 / 5.2 (36.6%)
• Swap (GB): 0.0 / 4.0 (0.0%)

Disk Usage:
• SSD (GB): 45 / 218 (20.6%)
• SSD (GB): 255 / 916 (27.8%)

2026-12-11T21:29:23Z
```

Command **/test**
```
Test notification: gRPC event stream is working correctly!
2026-12-11T21:52:35Z
```
```
Test event successfully sent to stream.
2026-12-11T21:52:35Z
```

Command **/backup**
```
Backup started. Synchronizing storage to external drive...
2026-12-11T21:53:49Z
```
```
Backup completed successfully. External drive powered off.
2026-12-11T21:56:16Z
```

Command **/reboot** (requires confirmation)
```
AAre you sure you want to reboot the server?
2026-12-10T07:15:20Z
[Yes] [No]
```
After pressing "Yes":
```
Server reboot initiated.
2026-12-10T07:15:23Z
```
```
Bot is shutting down.
2026-12-10T07:15:24Z
```
```
Bot loaded and ready.
2026-12-10T07:15:59Z
```

**Automatic notification from the agent**
```
Battery - charging (48%)
2026-12-11T07:15:47Z
```
```
Battery - full (100%)
2026-12-11T08:25:47Z
```

## Config Reload (SIGHUP)

The agent can reload its configuration (`agent/config.toml`) **without restart**.

After editing `config.toml` (e.g., changing monitoring intervals or thresholds), send `SIGHUP` to the agent process:

```bash
kill -HUP <pid_agenta>
```

Or, if the agent runs under systemd:

```bash
systemctl reload hsagent
```

The agent will re-parse `config.toml`, validate it, and apply new values on the fly. You should see in the agent logs:

```
"config reloaded successfully via SIGHUP"
```

If the new config is invalid, the agent keeps the previous configuration and logs an error — no restart is required.

## Features

- Monitoring of battery, CPU temperature, core load, RAM, swap, disks, and uptime
- gRPC server in the agent and gRPC client in the bot
- Real-time event stream (push notifications for alerts)
- Disk-backed notification queue: messages are not lost on bot restart
- Server reboot confirmation via inline buttons
- Agent runs as a systemd service on Ubuntu
- Bot runs in Docker (including CasaOS)

## Architecture

Two components interact via gRPC using the protocol defined in `proto/hsagent/v1/hsagent.proto`.

- **Agent** (`agent/`) — background service on Ubuntu, collects metrics, stores configuration in `agent/config.toml`, exposes gRPC API.
- **Telegram Bot** (`bot/`) — user interface, handles Telegram commands, calls agent gRPC methods, maintains a persistent event stream.

Full architecture: [`.dev/docs/architecture.md`](.dev/docs/architecture.md)

## Quick Start

### Requirements
- Go 1.21+
- Docker and Docker Compose (for the bot)
- Telegram bot token and Chat ID

### Build
```bash
# Agent
./.dev/cmd/build_agent.sh

# Bot (local binary)
./.dev/cmd/build_bot.sh

# Bot (Docker image)
./.dev/cmd/build_bot_docker.sh
```

### Configuration
- Agent: `agent/config.toml` — gRPC address, monitoring parameters, backup paths.
- Bot: copy `bot/.env.template` to `bot/.env` and set `TG_TOKEN` and `TG_CHAT_ID`.

## Deployment

| Component | Environment | Instructions |
|-----------|-------------|--------------|
| Agent | Ubuntu, systemd | [`.dev/docs/deploy_agent.md`](.dev/docs/deploy_agent.md) |
| Bot | Docker, CasaOS | [`.dev/docs/deploy_bot.md`](.dev/docs/deploy_bot.md) |

> **Tip:** Use `systemctl reload hsagent` to apply config changes without restarting the agent service.

## Telegram Bot Commands

| Command | Description |
|---------|-------------|
| `/status` | Current server state (battery, CPU, RAM, disk, uptime) |
| `/test` | Forced system self-test |
| `/backup` | Trigger storage backup |
| `/reboot` | Reboot the server (requires confirmation via buttons) |
| `/shutdown` | Shutdown the server (requires confirmation via buttons) |
| `/update` | Update the system (requires confirmation via buttons) |
| `/clean` | Remove unused packages and clean apt cache (requires confirmation via buttons) |
| `/help` | List of supported commands |

## Project Structure

```
agent/        # Monitoring agent (systemd service)
bot/          # Telegram bot (gRPC client)
proto/        # Protobuf gRPC service definition
e2e_test/     # Integration tests
.dev/cmd/     # Build and deploy scripts
.dev/docs/    # Documentation (architecture, deploy, workflow)
```

## Documentation

- [System architecture](.dev/docs/architecture.md)
- [Agent deployment (systemd/Ubuntu)](.dev/docs/deploy_agent.md)
- [Bot deployment (Docker/CasaOS)](.dev/docs/deploy_bot.md)
- [Development workflow](.dev/docs/workflow.md)
- Example usage / CasaOS installation (with screenshots) — see the "How it works" section above.
