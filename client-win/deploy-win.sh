#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Update aulawatch-agent-win.exe on a Windows 10/11 workstation with OpenSSH Server enabled.
# Stops the scheduled task cleanly, replaces the binary, verifies SHA-256, and restarts it
# inside the interactive user session (never runs the agent directly in Session 0).

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
WIN_HOST=""
WIN_USER=""
WIN_BIN="${SCRIPT_DIR}/dist/aulawatch-agent-win.exe"
WIN_TASK="AulaWatchSessionAgent"
WIN_DIR="C:/ProgramData/AulaWatch"

usage() {
    cat << 'EOF_USAGE'
Usage: ./client-win/deploy-win.sh --host <IP> --user <WINDOWS_USER> [options]

Deploy or update aulawatch-agent-win.exe on a Windows 10/11 host with OpenSSH Server.

Options:
  --host <IP>         Windows workstation IP or hostname (required)
  --user <user>       Windows SSH user (required)
  --bin <path>        Path to compiled exe (default: client-win/dist/aulawatch-agent-win.exe)
  --task <name>       Scheduled task name (default: AulaWatchSessionAgent)
  --remote-dir <dir>  Windows install directory (default: C:/ProgramData/AulaWatch)
  -h, --help          Show this help and exit

One-time setup on Windows 10/11 (PowerShell as Administrator):
  Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0
  Set-Service -Name sshd -StartupType Automatic; Start-Service sshd
EOF_USAGE
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --host) WIN_HOST="$2"; shift 2 ;;
        --user) WIN_USER="$2"; shift 2 ;;
        --bin) WIN_BIN="$2"; shift 2 ;;
        --task) WIN_TASK="$2"; shift 2 ;;
        --remote-dir) WIN_DIR="$2"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
    esac
done

[ -n "$WIN_HOST" ] && [ -n "$WIN_USER" ] || { usage >&2; exit 1; }
[ -f "$WIN_BIN" ] || { echo "ERROR: Binary not found: ${WIN_BIN} (run ./client-win/build.sh first)." >&2; exit 1; }
command -v scp >/dev/null 2>&1 && command -v ssh >/dev/null 2>&1 || {
    echo "ERROR: ssh and scp are required." >&2
    exit 1
}

LOCAL_SHA="$(sha256sum "$WIN_BIN" | awk '{print tolower($1)}')"
WIN_DIR_BACK="${WIN_DIR//\//\\}"
EXE_NAME="aulawatch-agent-win.exe"
REMOTE_NEW="${WIN_DIR}/${EXE_NAME}.new"
REMOTE_EXE_BACK="${WIN_DIR_BACK}\\${EXE_NAME}"
REMOTE_NEW_BACK="${WIN_DIR_BACK}\\${EXE_NAME}.new"

echo "==> [1/3] Uploading ${EXE_NAME} (sha256: ${LOCAL_SHA:0:12}...) to ${WIN_USER}@${WIN_HOST}:${REMOTE_NEW}"
scp "$WIN_BIN" "${WIN_USER}@${WIN_HOST}:${REMOTE_NEW}"

echo "==> [2/3] Stopping task '${WIN_TASK}', replacing binary, verifying SHA-256, and restarting..."
REMOTE_OUT="$(ssh "${WIN_USER}@${WIN_HOST}" \
    "schtasks /end /tn \"${WIN_TASK}\" >nul 2>&1 & taskkill /F /IM ${EXE_NAME} >nul 2>&1 & ping -n 3 127.0.0.1 >nul & move /Y \"${REMOTE_NEW_BACK}\" \"${REMOTE_EXE_BACK}\" && certutil -hashfile \"${REMOTE_EXE_BACK}\" SHA256 && schtasks /run /tn \"${WIN_TASK}\"" \
    | tr -d '\r')"

printf '%s\n' "$REMOTE_OUT"

REMOTE_SHA="$(printf '%s\n' "$REMOTE_OUT" | grep -E '^[0-9a-fA-F]{64}$' | head -n 1 | tr '[:upper:]' '[:lower:]' || true)"
echo "==> [3/3] Checking SHA-256..."
if [ "$REMOTE_SHA" != "$LOCAL_SHA" ]; then
    echo "ERROR: SHA-256 mismatch! local=${LOCAL_SHA} remote=${REMOTE_SHA:-missing}" >&2
    exit 1
fi

echo "✔ Deployed and restarted ${WIN_TASK} on ${WIN_HOST} (SHA-256 verified: ${LOCAL_SHA:0:12}...)"
