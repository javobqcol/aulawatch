#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Safe in-place updater for an already-installed aulawatch server.
# Updates /opt/aulawatch/{server,client}, regenerates the Contract v1 manifest,
# and restarts aulawatch-server — WITHOUT touching server.conf, tokens, rooms.json,
# PKI certificates, MediaMTX, or guacd.

set -euo pipefail

SERVER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SERVER_DIR}/.." && pwd)"
DO_PULL=0

usage() {
    cat << 'EOF_USAGE'
Usage: sudo ./server/update.sh [--pull]

Sync the current git checkout of aulawatch into /opt/aulawatch, refresh
/etc/linux-ad-gpo/extensions.d/aulawatch.json (preserving URLs), and restart
aulawatch-server.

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

echo "==> Updating /opt/aulawatch/server/..."
install -d -m 0755 /opt/aulawatch/server
rm -rf /opt/aulawatch/server/app /opt/aulawatch/server/portal /opt/aulawatch/server/scripts
cp -a "${SERVER_DIR}/app" /opt/aulawatch/server/app
cp -a "${SERVER_DIR}/portal" /opt/aulawatch/server/portal
if [ -d "${SERVER_DIR}/scripts" ]; then
    cp -a "${SERVER_DIR}/scripts" /opt/aulawatch/server/scripts
    chmod 0755 /opt/aulawatch/server/scripts/*.sh 2>/dev/null || true
fi
[ -f "${SERVER_DIR}/uninstall.sh" ] && install -m 0755 -o root -g root "${SERVER_DIR}/uninstall.sh" /opt/aulawatch/server/uninstall.sh
chown -R root:root /opt/aulawatch/server
chmod -R a+rX /opt/aulawatch/server

echo "==> Updating /opt/aulawatch/client/ (root:root for Cockpit client-deploy)..."
if [ -f "${REPO_DIR}/client/deploy.sh" ]; then
    rm -rf /opt/aulawatch/client/lib /opt/aulawatch/client/agent
    install -d -m 0755 /opt/aulawatch/client/lib /opt/aulawatch/client/agent
    install -m 0755 -o root -g root "${REPO_DIR}/client/deploy.sh" /opt/aulawatch/client/deploy.sh
    [ -f "${REPO_DIR}/client/uninstall.sh" ] && install -m 0755 -o root -g root "${REPO_DIR}/client/uninstall.sh" /opt/aulawatch/client/uninstall.sh
    cp -a "${REPO_DIR}/client/lib/." /opt/aulawatch/client/lib/
    cp -a "${REPO_DIR}/client/agent/." /opt/aulawatch/client/agent/
    chown -R root:root /opt/aulawatch/client
    chmod -R a+rX /opt/aulawatch/client
fi

if [ -f "${REPO_DIR}/docs/man/aulawatch.8" ]; then
    install -d -m 0755 /usr/local/share/man/man8
    install -m 0644 -o root -g root "${REPO_DIR}/docs/man/aulawatch.8" /usr/local/share/man/man8/aulawatch.8
    if command -v mandb >/dev/null 2>&1; then
        mandb -q /usr/local/share/man >/dev/null 2>&1 || true
    fi
fi

# Refresh Contract v1 extension manifest (preserving existing ui_url / health_url)
MANIFEST_PATH="/etc/linux-ad-gpo/extensions.d/aulawatch.json"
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
        PYTHONPATH=/opt/aulawatch/server python3 -m app.manifest "${ARGS[@]}"
        chown root:root "$MANIFEST_PATH"
        chmod 0644 "$MANIFEST_PATH"
    fi
fi

# Register Contract v1 DC backup include list so linux-ad-gpo-backup captures AulaWatch state
if [ -d /etc/linux-ad-gpo ]; then
    install -d -m 0755 /etc/linux-ad-gpo/backup-include.d
    printf '/etc/aulawatch\n/var/lib/aulawatch\n' > /etc/linux-ad-gpo/backup-include.d/aulawatch.list
    chmod 0644 /etc/linux-ad-gpo/backup-include.d/aulawatch.list
fi

# Ensure service user can atomically update rooms.json inside /etc/aulawatch
if [ -d /etc/aulawatch ] && getent group aulawatch >/dev/null 2>&1; then
    chown root:aulawatch /etc/aulawatch
    chmod 0770 /etc/aulawatch
fi

echo "==> Restarting aulawatch-server.service..."
systemctl restart aulawatch-server.service

AULAWATCH_PORT="8443"
if [ -r /etc/aulawatch/server.conf ]; then
    _lw_port=$(awk -F= '/^AULAWATCH_PORT=/{gsub(/"/,"",$2); print $2; exit}' /etc/aulawatch/server.conf 2>/dev/null || true)
    [ -n "$_lw_port" ] && AULAWATCH_PORT="$_lw_port"
fi
sleep 1
echo "==> Health check:"
curl -sk --max-time 5 "https://127.0.0.1:${AULAWATCH_PORT}/api/v1/health" && echo ""
echo "✔ Update complete. Hard-refresh the Teacher Portal (Ctrl+Shift+R) if open."
