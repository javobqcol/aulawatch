#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Safe in-place updater for an already-installed labwatch server.
# Updates /opt/labwatch/{server,client}, regenerates the Contract v1 manifest,
# and restarts labwatch-server — WITHOUT touching server.conf, tokens, rooms.json,
# PKI certificates, MediaMTX, or guacd.

set -euo pipefail

SERVER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SERVER_DIR}/.." && pwd)"
DO_PULL=0

usage() {
    cat << 'EOF_USAGE'
Usage: sudo ./server/update.sh [--pull]

Sync the current git checkout of labwatch into /opt/labwatch, refresh
/etc/linux-ad-gpo/extensions.d/labwatch.json (preserving URLs), and restart
labwatch-server.

Options:
  --pull     Run `git pull --ff-only` before applying the update
  -h, --help Show this help and exit
EOF_USAGE
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --pull) DO_PULL=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
    esac
done

[ "${EUID:-$(id -u)}" -eq 0 ] || { echo "ERROR: Run with sudo." >&2; exit 1; }

if [ "$DO_PULL" = "1" ]; then
    echo "==> Pulling latest changes (git pull --ff-only)..."
    git -C "$REPO_DIR" pull --ff-only
fi

echo "==> Updating /opt/labwatch/server/..."
install -d -m 0755 /opt/labwatch/server
rm -rf /opt/labwatch/server/app /opt/labwatch/server/portal /opt/labwatch/server/scripts
cp -a "${SERVER_DIR}/app" /opt/labwatch/server/app
cp -a "${SERVER_DIR}/portal" /opt/labwatch/server/portal
if [ -d "${SERVER_DIR}/scripts" ]; then
    cp -a "${SERVER_DIR}/scripts" /opt/labwatch/server/scripts
    chmod 0755 /opt/labwatch/server/scripts/*.sh 2>/dev/null || true
fi
[ -f "${SERVER_DIR}/uninstall.sh" ] && install -m 0755 -o root -g root "${SERVER_DIR}/uninstall.sh" /opt/labwatch/server/uninstall.sh
chown -R root:root /opt/labwatch/server
chmod -R a+rX /opt/labwatch/server

echo "==> Updating /opt/labwatch/client/ (root:root for Cockpit client-deploy)..."
if [ -f "${REPO_DIR}/client/deploy.sh" ]; then
    rm -rf /opt/labwatch/client/lib /opt/labwatch/client/agent
    install -d -m 0755 /opt/labwatch/client/lib /opt/labwatch/client/agent
    install -m 0755 -o root -g root "${REPO_DIR}/client/deploy.sh" /opt/labwatch/client/deploy.sh
    [ -f "${REPO_DIR}/client/uninstall.sh" ] && install -m 0755 -o root -g root "${REPO_DIR}/client/uninstall.sh" /opt/labwatch/client/uninstall.sh
    cp -a "${REPO_DIR}/client/lib/." /opt/labwatch/client/lib/
    cp -a "${REPO_DIR}/client/agent/." /opt/labwatch/client/agent/
    chown -R root:root /opt/labwatch/client
    chmod -R a+rX /opt/labwatch/client
fi

if [ -f "${REPO_DIR}/docs/man/labwatch.8" ]; then
    install -d -m 0755 /usr/local/share/man/man8
    install -m 0644 -o root -g root "${REPO_DIR}/docs/man/labwatch.8" /usr/local/share/man/man8/labwatch.8
    if command -v mandb >/dev/null 2>&1; then
        mandb -q /usr/local/share/man >/dev/null 2>&1 || true
    fi
fi

# Refresh Contract v1 extension manifest (preserving existing ui_url / health_url)
MANIFEST_PATH="/etc/linux-ad-gpo/extensions.d/labwatch.json"
if [ -f "$MANIFEST_PATH" ]; then
    echo "==> Refreshing ${MANIFEST_PATH}..."
    read -r UI_URL HEALTH_URL < <(python3 -c '
import json, sys
d = json.load(open(sys.argv[1]))
print(d.get("ui_url", ""), d.get("health_url", ""))
' "$MANIFEST_PATH")
    if [ -n "${UI_URL:-}" ]; then
        ARGS=(--ui-url "$UI_URL" --out "$MANIFEST_PATH")
        [ -n "${HEALTH_URL:-}" ] && ARGS+=(--health-url "$HEALTH_URL")
        PYTHONPATH=/opt/labwatch/server python3 -m app.manifest "${ARGS[@]}"
        chown root:root "$MANIFEST_PATH"
        chmod 0644 "$MANIFEST_PATH"
    fi
fi

# Register Contract v1 DC backup include list so linux-ad-gpo-backup captures LabWatch state
if [ -d /etc/linux-ad-gpo ]; then
    install -d -m 0755 /etc/linux-ad-gpo/backup-include.d
    printf '/etc/labwatch\n/var/lib/labwatch\n' > /etc/linux-ad-gpo/backup-include.d/labwatch.list
    chmod 0644 /etc/linux-ad-gpo/backup-include.d/labwatch.list
fi

# Ensure service user can atomically update rooms.json inside /etc/labwatch
if [ -d /etc/labwatch ] && getent group labwatch >/dev/null 2>&1; then
    chown root:labwatch /etc/labwatch
    chmod 0770 /etc/labwatch
fi

echo "==> Restarting labwatch-server.service..."
systemctl restart labwatch-server.service

LABWATCH_PORT="8443"
if [ -r /etc/labwatch/server.conf ]; then
    _lw_port=$(awk -F= '/^LABWATCH_PORT=/{gsub(/"/,"",$2); print $2; exit}' /etc/labwatch/server.conf 2>/dev/null || true)
    [ -n "$_lw_port" ] && LABWATCH_PORT="$_lw_port"
fi
sleep 1
echo "==> Health check:"
curl -sk --max-time 5 "https://127.0.0.1:${LABWATCH_PORT}/api/v1/health" && echo ""
echo "✔ Update complete. Hard-refresh the Teacher Portal (Ctrl+Shift+R) if open."
