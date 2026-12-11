#!/usr/bin/env bash
set -euo pipefail

# =============================================================================
# Deployment Script for Home Monitor Agent (hsagent)
#
# Examples:
#   # Using default remote host (192.168.50.201) and user (andrey):
#   ./.dev/cmd/deploy_agent.sh
#
#   # Specifying remote host and user explicitly via environment variables:
#   REMOTE_HOST=192.168.50.201 REMOTE_USER=andrey ./.dev/cmd/deploy_agent.sh
#
#
# Modifying the /etc/sudoers file via visudo:
# sudo visudo
#
# Go to end of file
# Declare a list of allowed commands:
# Cmnd_Alias HSAGENT_CMDS = /usr/bin/systemctl start hsagent, \
#                           /usr/bin/systemctl stop hsagent, \
#                           /usr/bin/systemctl restart hsagent, \
#                           /usr/bin/systemctl status hsagent *, \
#                           /usr/bin/systemctl daemon-reload, \
#                           /usr/bin/cp /opt/homemonitor/hsagent.service /etc/systemd/system/hsagent.service
#
# Assign access rights to a user:
# andrey ALL=(ALL) NOPASSWD: HSAGENT_CMDS
# =============================================================================

# Trap: выводит номер строки, на которой произошла ошибка, и завершает работу
on_error() {
    local exit_code=$?
    local line=$1
    echo "Error: deployment failed at line $line (exit code $exit_code)" >&2
    exit $exit_code
}
trap 'on_error $LINENO' ERR

# Configuration variables (can be overridden via environment variables or edited here)
REMOTE_USER="${REMOTE_USER:-andrey}"
REMOTE_HOST="${REMOTE_HOST:-192.168.50.201}"
REMOTE_DIR="${REMOTE_DIR:-/opt/homemonitor}"
BINARY_NAME="agent_bin"
LOCAL_BINARY_PATH="./$BINARY_NAME"

# Проверка обязательных переменных (после присвоения значений по умолчанию)
: "${REMOTE_USER:?REMOTE_USER is not set}"
: "${REMOTE_HOST:?REMOTE_HOST is not set}"
: "${REMOTE_DIR:?REMOTE_DIR is not set}"

# Резервная проверка для старых оболочек без поддержки ${VAR:?}
if [ -z "$REMOTE_HOST" ]; then
    echo "Error: REMOTE_HOST is not set."
    echo "Usage: REMOTE_HOST=192.168.50.201 ./.dev/cmd/deploy_agent.sh"
    exit 1
fi

echo "=== 1. Building Go binary for Linux amd64 ==="
if ! .dev/cmd/build_agent.sh; then
    echo "Error: failed to build agent binary" >&2
    exit 1
fi

echo "=== 2. Syncing binary and config via rsync ==="
# Убеждаемся, что директория существует (права у пользователя andrey)
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "mkdir -p ${REMOTE_DIR}"; then
    echo "Error: failed to create remote directory ${REMOTE_DIR}" >&2
    exit 1
fi

# rsync передает только изменившиеся файлы по SSH-ключу
if ! rsync -avz "$LOCAL_BINARY_PATH" "${REMOTE_USER}@${REMOTE_HOST}:${REMOTE_DIR}/$BINARY_NAME"; then
    echo "Error: failed to rsync binary to remote host" >&2
    exit 1
fi

if [ -f "agent/config.toml" ]; then
    if ! rsync -avz "agent/config.toml" "${REMOTE_USER}@${REMOTE_HOST}:${REMOTE_DIR}/config.toml"; then
        echo "Error: failed to rsync config.toml to remote host" >&2
        exit 1
    fi
fi

if [ -f "agent/hsagent.service" ]; then
    # Синхронизируем сервис прямо в рабочую папку
    if ! rsync -avz "agent/hsagent.service" "${REMOTE_USER}@${REMOTE_HOST}:${REMOTE_DIR}/hsagent.service"; then
        echo "Error: failed to rsync hsagent.service to remote host" >&2
        exit 1
    fi
    
    # Копируем в системную папку systemd
    if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo cp ${REMOTE_DIR}/hsagent.service /etc/systemd/system/hsagent.service && sudo systemctl daemon-reload"; then
        echo "Error: failed to install systemd service unit" >&2
        exit 1
    fi
fi

echo "=== 3. Setting execution permissions ==="
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "chmod +x ${REMOTE_DIR}/$BINARY_NAME"; then
    echo "Error: failed to set execution permissions on remote binary" >&2
    exit 1
fi

echo "=== 4. Seamless service restart ==="
# Сервис перезапускается атомарно за доли секунды без предварительной остановки
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo systemctl restart hsagent"; then
    echo "Error: failed to restart hsagent service" >&2
    exit 1
fi

echo "=== 5. Checking service status ==="
if ! ssh "${REMOTE_USER}@${REMOTE_HOST}" "sudo systemctl status hsagent --no-pager"; then
    echo "Error: hsagent service status check failed" >&2
    exit 1
fi

echo "=== Deployment completed successfully! ==="