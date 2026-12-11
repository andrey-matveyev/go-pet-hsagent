#!/usr/bin/env bash
set -euo pipefail

# =============================================================================
# Deployment Script for Server Monitor Bot (hsagent-bot Docker via CasaOS)
#
# Examples:
#   # Using default remote host (192.168.50.201) and user (andrey):
#   ./.dev/cmd/deploy_bot_docker.sh
#
#   # Specifying remote host and user explicitly via environment variables:
#   REMOTE_HOST=192.168.50.201 REMOTE_USER=andrey ./.dev/cmd/deploy_bot_docker.sh
#
# Prerequisites on Remote Server:
#   1. Create directories and ensure permissions:
#      sudo mkdir -p /opt/hsagent-bot /var/lib/casaos/apps/hsagent-bot
#      sudo chown -R andrey:andrey /opt/hsagent-bot /var/lib/casaos/apps/hsagent-bot
#   2. Create mandatory .env file in /var/lib/casaos/apps/hsagent-bot/.env:
#      TG_TOKEN=your_bot_token
#      TG_CHAT_ID=your_chat_id
#      AGENT_ADDR=127.0.0.1:50051
#   3. Configure sudoers via `sudo visudo` for NOPASSWD execution of docker/cp commands:
#      Cmnd_Alias BOT_CMDS = /usr/bin/docker load -i /opt/hsagent-bot/hsagent-bot.tar, \
#                            /usr/bin/docker compose *, \
#                            /usr/bin/docker rm -f hs_bot_container, \
#                            /usr/bin/docker ps *, \
#                            /usr/bin/cp /opt/hsagent-bot/docker-compose.yml /var/lib/casaos/apps/hsagent-bot/docker-compose.yml
#      andrey ALL=(ALL) NOPASSWD: BOT_CMDS
# =============================================================================

# Trap: выводит номер строки, на которой произошла ошибка, и очищает временные файлы
LOCAL_TAR=""
on_error() {
    local exit_code=$?
    local line=$1
    echo "Error: deployment failed at line $line (exit code $exit_code)" >&2
    # Очистка временного tar-архива при аварийном завершении
    if [ -n "$LOCAL_TAR" ] && [ -f "$LOCAL_TAR" ]; then
        rm -f "$LOCAL_TAR" 2>/dev/null || true
    fi
    exit $exit_code
}
trap 'on_error $LINENO' ERR

# Configuration variables (can be overridden via environment variables or edited here)
REMOTE_USER="${REMOTE_USER:-andrey}"
REMOTE_HOST="${REMOTE_HOST:-192.168.50.201}"
REMOTE_DIR="${REMOTE_DIR:-/opt/hsagent-bot}"
CASAOS_APP_DIR="${CASAOS_APP_DIR:-/var/lib/casaos/apps/hsagent-bot}"
IMAGE_NAME="hsagent-bot:latest"
TAR_NAME="hsagent-bot.tar"

# Проверка обязательных переменных (после присвоения значений по умолчанию)
: "${REMOTE_USER:?REMOTE_USER is not set}"
: "${REMOTE_HOST:?REMOTE_HOST is not set}"
: "${REMOTE_DIR:?REMOTE_DIR is not set}"
: "${CASAOS_APP_DIR:?CASAOS_APP_DIR is not set}"
: "${IMAGE_NAME:?IMAGE_NAME is not set}"
: "${TAR_NAME:?TAR_NAME is not set}"

# Проверка обязательных переменных (резервная)
if [ -z "$REMOTE_HOST" ]; then
    echo "Error: REMOTE_HOST is not set."
    echo "Usage: REMOTE_HOST=192.168.50.201 ./.dev/cmd/deploy_bot_docker.sh"
    exit 1
fi

echo "=== 1. Building Docker image locally ==="
if ! .dev/cmd/build_bot_docker.sh; then
    echo "Error: failed to build bot docker image" >&2
    exit 1
fi

echo "=== 2. Saving Docker image to tar archive ==="
LOCAL_TAR="/tmp/${TAR_NAME}"
if ! docker save "$IMAGE_NAME" -o "$LOCAL_TAR"; then
    echo "Error: failed to save docker image to tar archive" >&2
    exit 1
fi

echo "=== 3. Syncing docker-compose.yml and image archive via rsync ==="
if ! rsync -avz "$LOCAL_TAR" "${REMOTE_USER}@${REMOTE_HOST}:${REMOTE_DIR}/${TAR_NAME}"; then
    echo "Error: failed to rsync image archive to remote host" >&2
    exit 1
fi

if ! rsync -avz "bot/docker-compose.yml" "${REMOTE_USER}@${REMOTE_HOST}:${REMOTE_DIR}/docker-compose.yml"; then
    echo "Error: failed to rsync docker-compose.yml to remote host" >&2
    exit 1
fi

echo "=== 4. Verifying mandatory .env file on remote server ==="
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "if [ ! -f ${CASAOS_APP_DIR}/.env ]; then echo 'Error: Required .env file is missing at ${CASAOS_APP_DIR}/.env on remote server!' >&2; exit 1; fi"; then
    echo "Error: mandatory .env file is missing on remote server" >&2
    exit 1
fi

echo "=== 5. Deploying on remote server ==="
# Удаляем старый контейнер с таким же именем, если он остался от прежних ручных запусков
ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo docker rm -f hs_bot_container || true"

if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo docker load -i ${REMOTE_DIR}/${TAR_NAME}"; then
    echo "Error: failed to load docker image on remote host" >&2
    exit 1
fi

# Копируем docker-compose.yml в папку приложения CasaOS
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo cp ${REMOTE_DIR}/docker-compose.yml ${CASAOS_APP_DIR}/docker-compose.yml"; then
    echo "Error: failed to copy docker-compose.yml to casaos app dir" >&2
    exit 1
fi

# Запускаем через docker compose в папке CasaOS (чтобы подтянулся .env)
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "cd ${CASAOS_APP_DIR} && sudo docker compose down --remove-orphans || true && sudo docker compose up -d"; then
    echo "Error: failed to start bot container via docker compose" >&2
    exit 1
fi

echo "=== 6. Checking container status ==="
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo docker ps --filter name=hs_bot_container"; then
    echo "Error: failed to check container status" >&2
    exit 1
fi

# Убираем локальный временный тар-архив только при успешном завершении
rm -f "$LOCAL_TAR"
LOCAL_TAR=""

echo "=== Bot Docker deployment completed successfully! ==="




