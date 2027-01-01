#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# aulawatch — Extension #1 Server Installer (Unified HTTPS :8443 Teacher Portal + Agent API)
# Integrates strictly via linux-ad-gpo Extension Contract v1.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

CORE_CONF="/etc/linux-ad-gpo/server.conf"
AULAWATCH_PORT="${AULAWATCH_PORT:-8443}"
AULAWATCH_BIND="${AULAWATCH_BIND:-0.0.0.0}"
CORE_API_URL=""
CORE_TOKEN=""
DOMAIN=""
DC_FQDN=""
SERVER_IP=""
ORG_NAME=""
ADMIN_GROUPS="${ADMIN_GROUPS:-domain admins,aulawatch-admins}"
TEACHER_GROUPS="${TEACHER_GROUPS:-teachers,docentes,aulawatch-teachers}"
SKIP_PRESET="${SKIP_PRESET:-0}"
APPLY_PRESET="${APPLY_PRESET:-0}"

usage() {
    cat << 'EOF_USAGE'
Usage: sudo ./server/install.sh [options]

Install aulawatch-server (Extension #1 for linux-ad-gpo): unified HTTPS :8443
Teacher Portal, WebSocket noVNC remote control proxy, and workstation agent API.
Integrates strictly through linux-ad-gpo Extension Contract v1.

Options:
  --port <port>              Unified HTTPS port (default: 8443)
  --core-url <url>           Override linux-ad-gpo Core API URL
  --core-token <token>       Provide pre-created extension:read token (for remote install)
  --admin-groups <csv>       AD groups granted admin role
  --teacher-groups <csv>     AD groups granted teacher role
  --apply-preset             Apply classroom starter GPOs if domain has no GPOs yet
  --skip-preset              Skip classroom starter preset prompt
  --yes, -y                  Non-interactive install (skips interactive preset prompt)
  -h, --help                 Show this help and exit

Examples:
  sudo ./server/install.sh
  sudo ./server/install.sh --port 8443 --skip-preset
  sudo ./server/install.sh --teacher-groups "teachers,faculty" --apply-preset

See also: man aulawatch(8), man linux-ad-gpo(8)
EOF_USAGE
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --port)           AULAWATCH_PORT="$2"; shift 2 ;;
        --core-url)       CORE_API_URL="$2"; shift 2 ;;
        --core-token)     CORE_TOKEN="$2"; shift 2 ;;
        --admin-groups)   ADMIN_GROUPS="$2"; shift 2 ;;
        --teacher-groups) TEACHER_GROUPS="$2"; shift 2 ;;
        --apply-preset)   APPLY_PRESET=1; shift ;;
        --skip-preset)    SKIP_PRESET=1; shift ;;
        --yes|-y)         SKIP_PRESET=1; shift ;;
        -h|--help)        usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
    esac
done

[ "${EUID:-$(id -u)}" -eq 0 ] || { echo "ERROR: Run with sudo." >&2; exit 1; }

# 1. Auto-discover linux-ad-gpo Contract v1 configuration
if [ -r "$CORE_CONF" ]; then
    # shellcheck source=/dev/null
    source "$CORE_CONF"
fi

DOMAIN="${DOMAIN:-ad.example.internal}"
ORG_NAME="${ORG_NAME:-Organization}"
DC_HOSTNAME="${DC_HOSTNAME:-dc01}"
DC_FQDN="${DC_FQDN:-${DC_HOSTNAME}.${DOMAIN}}"
SERVER_IP="${SERVER_IP:-$(hostname -I 2>/dev/null | awk '{print $1}')}"
GPO_API_PORT="${GPO_API_PORT:-8760}"
GPO_API_TLS="${GPO_API_TLS:-1}"
if [ -z "$CORE_API_URL" ]; then
    _scheme="https"
    [ "$GPO_API_TLS" = "0" ] && _scheme="http"
    CORE_API_URL="${_scheme}://127.0.0.1:${GPO_API_PORT}"
fi

echo "==> Installing aulawatch-server v2.1 (domain: ${DOMAIN}, HTTPS :${AULAWATCH_PORT})"

# 2. Packages (ldap-utils for LDAPS/StartTLS AD authentication, openssl for TLS cert, novnc for interactive remote control)
DEBIAN_FRONTEND=noninteractive apt-get update -qq >/dev/null 2>&1 || true
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq python3 ldap-utils openssl curl novnc >/dev/null

# 3. Dedicated unprivileged service user & directories
if ! id -u aulawatch >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin aulawatch
fi

install -d -m 0755 /opt/aulawatch/server /etc/aulawatch/pki /var/lib/aulawatch /var/log/aulawatch /run/aulawatch/screens
install -d -m 0770 -o root -g aulawatch /etc/aulawatch
chown root:aulawatch /etc/aulawatch /etc/aulawatch/pki
chmod 0770 /etc/aulawatch
chmod 0750 /etc/aulawatch/pki
chown -R aulawatch:aulawatch /var/lib/aulawatch /var/log/aulawatch /run/aulawatch

# 4. Install Python application, helper scripts & bilingual Teacher Portal assets
rm -rf /opt/aulawatch/server/app /opt/aulawatch/server/portal /opt/aulawatch/server/scripts
cp -a "${SCRIPT_DIR}/app" /opt/aulawatch/server/app
cp -a "${SCRIPT_DIR}/portal" /opt/aulawatch/server/portal
if [ -d "${SCRIPT_DIR}/scripts" ]; then
    cp -a "${SCRIPT_DIR}/scripts" /opt/aulawatch/server/scripts
    chmod 0755 /opt/aulawatch/server/scripts/*.sh 2>/dev/null || true
fi
if [ -f "${SCRIPT_DIR}/uninstall.sh" ]; then
    install -m 0755 "${SCRIPT_DIR}/uninstall.sh" /opt/aulawatch/server/uninstall.sh
fi
chmod -R a+rX /opt/aulawatch/server

# 4b. Stage client bundle under /opt/aulawatch/client/ for Contract v1 client_deploy hook
REPO_CLIENT_DIR="${SCRIPT_DIR}/../client"
if [ -f "${REPO_CLIENT_DIR}/deploy.sh" ]; then
    install -d -m 0755 /opt/aulawatch/client/lib /opt/aulawatch/client/agent
    install -m 0755 -o root -g root "${REPO_CLIENT_DIR}/deploy.sh" /opt/aulawatch/client/deploy.sh
    [ -f "${REPO_CLIENT_DIR}/uninstall.sh" ] && install -m 0755 -o root -g root "${REPO_CLIENT_DIR}/uninstall.sh" /opt/aulawatch/client/uninstall.sh
    cp -a "${REPO_CLIENT_DIR}/lib/." /opt/aulawatch/client/lib/
    cp -a "${REPO_CLIENT_DIR}/agent/." /opt/aulawatch/client/agent/
    chown -R root:root /opt/aulawatch/client
    chmod -R a+rX /opt/aulawatch/client
fi

# 4c. Install man page aulawatch(8)
if [ -f "${SCRIPT_DIR}/../docs/man/aulawatch.8" ]; then
    install -d -m 0755 /usr/local/share/man/man8
    install -m 0644 -o root -g root "${SCRIPT_DIR}/../docs/man/aulawatch.8" /usr/local/share/man/man8/aulawatch.8
    if command -v mandb >/dev/null 2>&1; then
        mandb -q /usr/local/share/man >/dev/null 2>&1 || true
    fi
fi

# 5. Scoped Core API token (extension:read), agent token, and HMAC session secret
if [ -n "$CORE_TOKEN" ]; then
    (umask 077; printf '%s\n' "$CORE_TOKEN" > /etc/aulawatch/core-read.token)
elif [ ! -s /etc/aulawatch/core-read.token ] && command -v linux-ad-gpo-token >/dev/null 2>&1; then
    echo "==> Provisioning scoped 'extension:read' token from linux-ad-gpo..."
    if ! linux-ad-gpo-token create aulawatch-server extension:read --out /etc/aulawatch/core-read.token >/dev/null 2>&1; then
        echo "WARN: Could not auto-create core token; create manually with: linux-ad-gpo-token create aulawatch-server extension:read --out /etc/aulawatch/core-read.token" >&2
    fi
fi

if [ ! -s /etc/aulawatch/agent.token ]; then
    (umask 077; openssl rand -hex 24 > /etc/aulawatch/agent.token)
fi
if [ ! -s /etc/aulawatch/session.secret ]; then
    (umask 077; openssl rand -hex 32 > /etc/aulawatch/session.secret)
fi
chown root:aulawatch /etc/aulawatch/core-read.token /etc/aulawatch/agent.token /etc/aulawatch/session.secret 2>/dev/null || true
chmod 0640 /etc/aulawatch/core-read.token /etc/aulawatch/agent.token /etc/aulawatch/session.secret 2>/dev/null || true

# 6. HTTPS :8443 Certificate (signed by linux-ad-gpo Domain CA when available)
CERT_CRT="/etc/aulawatch/pki/server.crt"
CERT_KEY="/etc/aulawatch/pki/server.key"
CA_PEM="/etc/linux-ad-gpo/pki/ca.pem"
CA_KEY="/etc/linux-ad-gpo/pki/ca.key"

if [ ! -s "$CERT_CRT" ] || [ ! -s "$CERT_KEY" ]; then
    _host_short=$(hostname -s 2>/dev/null || echo "aulawatch")
    _san="DNS:${DC_FQDN},DNS:${_host_short}.${DOMAIN},DNS:${_host_short},DNS:localhost,IP:127.0.0.1"
    [ -n "$SERVER_IP" ] && _san+=",IP:${SERVER_IP}"

    _ext_cfg=$(mktemp /tmp/lw_ext_XXXXXX.cnf)
    trap 'rm -f "$_ext_cfg" /tmp/lw_srv.csr' EXIT
    cat > "$_ext_cfg" << EOF_EXT
[v3_req]
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = ${_san}
EOF_EXT

    openssl genrsa -out "$CERT_KEY" 2048 >/dev/null 2>&1
    if [ -r "$CA_PEM" ] && [ -r "$CA_KEY" ]; then
        echo "==> Signing HTTPS :${AULAWATCH_PORT} certificate with Domain CA (${CA_PEM})..."
        openssl req -new -key "$CERT_KEY" -subj "/CN=${DC_FQDN}/O=${ORG_NAME}" -out /tmp/lw_srv.csr >/dev/null 2>&1
        openssl x509 -req -in /tmp/lw_srv.csr -CA "$CA_PEM" -CAkey "$CA_KEY" -CAcreateserial \
            -out "$CERT_CRT" -days 1825 -sha256 -extfile "$_ext_cfg" -extensions v3_req >/dev/null 2>&1
        rm -f /tmp/lw_srv.csr
    else
        echo "==> Generating self-signed HTTPS :${AULAWATCH_PORT} certificate..."
        openssl req -x509 -new -key "$CERT_KEY" -out "$CERT_CRT" -days 1825 -sha256 \
            -subj "/CN=${DC_FQDN}/O=${ORG_NAME}" -addext "subjectAltName=${_san}" >/dev/null 2>&1
    fi
    chown root:aulawatch "$CERT_KEY" "$CERT_CRT"
    chmod 0640 "$CERT_KEY"
    chmod 0644 "$CERT_CRT"
fi

# 7. Default rooms.json (if missing) & /etc/aulawatch/server.conf
if [ ! -f /etc/aulawatch/rooms.json ]; then
    cat > /etc/aulawatch/rooms.json << 'EOF_ROOMS'
[
  {
    "id": "default",
    "name": "All Workstations",
    "match_type": "all",
    "match_value": "",
    "allowed_groups": [],
    "wol_broadcast": ""
  }
]
EOF_ROOMS
    chown root:aulawatch /etc/aulawatch/rooms.json
    chmod 0660 /etc/aulawatch/rooms.json
fi

# Copy Domain CA & Samba AD DC TLS CA so unprivileged aulawatch verifies both Core API and LDAPS strictly
DOMAIN_CA_COPY="/etc/aulawatch/pki/domain-ca.pem"
if [ -r "$CA_PEM" ]; then
    install -m 0644 -o root -g aulawatch "$CA_PEM" "$DOMAIN_CA_COPY"
fi
LDAP_CA_CERT="/etc/aulawatch/pki/samba-ca.pem"
if [ -r /var/lib/samba/private/tls/ca.pem ]; then
    install -m 0644 -o root -g aulawatch /var/lib/samba/private/tls/ca.pem "$LDAP_CA_CERT"
fi

cat > /etc/aulawatch/server.conf << EOF_CONF
# aulawatch Server Configuration (Extension #1 on linux-ad-gpo Contract v1)
ORG_NAME="${ORG_NAME}"
DOMAIN="${DOMAIN}"
REALM="${DOMAIN^^}"
DC_FQDN="${DC_FQDN}"
LDAP_URL="ldaps://${DC_FQDN}:636"
LDAP_STARTTLS="0"
LDAP_CA_CERT="${LDAP_CA_CERT}"
AULAWATCH_BIND="${AULAWATCH_BIND}"
AULAWATCH_PORT="${AULAWATCH_PORT}"
AULAWATCH_TLS="1"
TLS_CERT="${CERT_CRT}"
TLS_KEY="${CERT_KEY}"
CA_CERT="${DOMAIN_CA_COPY}"
CORE_API_URL="${CORE_API_URL}"
CORE_TOKEN_FILE="/etc/aulawatch/core-read.token"
AGENT_TOKEN_FILE="/etc/aulawatch/agent.token"
SESSION_SECRET_FILE="/etc/aulawatch/session.secret"
ROOMS_FILE="/etc/aulawatch/rooms.json"
STATE_DIR="/var/lib/aulawatch"
SCREENS_DIR="/run/aulawatch/screens"
AUDIT_LOG="/var/log/aulawatch/audit.jsonl"
PORTAL_DIR="/opt/aulawatch/server/portal"
ADMIN_GROUPS="${ADMIN_GROUPS}"
TEACHER_GROUPS="${TEACHER_GROUPS}"
EOF_CONF
chown root:aulawatch /etc/aulawatch/server.conf
chmod 0640 /etc/aulawatch/server.conf

# 8. Register Extension #1 manifest in linux-ad-gpo Contract v1 extensions.d/ (with school wizard_presets)
if [ -d /etc/linux-ad-gpo/extensions.d ]; then
    PYTHONPATH=/opt/aulawatch/server python3 -m app.manifest \
        --ui-url "https://${SERVER_IP:-$DC_FQDN}:${AULAWATCH_PORT}" \
        --health-url "https://127.0.0.1:${AULAWATCH_PORT}/api/v1/health" \
        --out /etc/linux-ad-gpo/extensions.d/aulawatch.json
    chmod 0644 /etc/linux-ad-gpo/extensions.d/aulawatch.json
fi

# 9. SSD-safe tmpfs mount for live JPEG thumbnails + hardened systemd service + logrotate
cat > /etc/tmpfiles.d/aulawatch.conf << 'EOF_TMPF'
d /run/aulawatch 0755 aulawatch aulawatch -
d /run/aulawatch/screens 0750 aulawatch aulawatch -
EOF_TMPF
systemd-tmpfiles --create /etc/tmpfiles.d/aulawatch.conf >/dev/null 2>&1 || true

cat > /etc/systemd/system/run-aulawatch-screens.mount << 'EOF_MNT'
[Unit]
Description=RAM tmpfs for AulaWatch live screen thumbnails
After=local-fs.target

[Mount]
What=tmpfs
Where=/run/aulawatch/screens
Type=tmpfs
Options=mode=0750,uid=aulawatch,gid=aulawatch,size=64M,noexec,nosuid,nodev

[Install]
WantedBy=multi-user.target
EOF_MNT

cat > /etc/systemd/system/aulawatch-server.service << 'EOF_SVC'
[Unit]
Description=AulaWatch Unified HTTPS Teacher Portal & Agent API (:8443)
After=network-online.target run-aulawatch-screens.mount linux-ad-gpo-api.service
Wants=network-online.target run-aulawatch-screens.mount

[Service]
Type=simple
User=aulawatch
Group=aulawatch
WorkingDirectory=/opt/aulawatch/server
Environment=PYTHONPATH=/opt/aulawatch/server
ExecStart=/usr/bin/python3 -m app.server --config /etc/aulawatch/server.conf
Restart=on-failure
RestartSec=3
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/var/lib/aulawatch /var/log/aulawatch /run/aulawatch/screens /etc/aulawatch

[Install]
WantedBy=multi-user.target
EOF_SVC

cat > /etc/logrotate.d/aulawatch << 'EOF_LR'
/var/log/aulawatch/audit.jsonl {
    weekly
    rotate 12
    compress
    missingok
    notifempty
    create 0640 aulawatch aulawatch
}
EOF_LR

systemctl daemon-reload
systemctl enable --now run-aulawatch-screens.mount >/dev/null 2>&1 || true
systemctl enable --now aulawatch-server.service
systemctl restart aulawatch-server.service
sleep 1

if curl -fsS --cacert "$CA_PEM" "https://127.0.0.1:${AULAWATCH_PORT}/api/v1/health" >/dev/null 2>&1 \
   || curl -fsSk "https://127.0.0.1:${AULAWATCH_PORT}/api/v1/health" >/dev/null 2>&1; then
    echo "✔ aulawatch-server active and healthy at https://${SERVER_IP:-$DC_FQDN}:${AULAWATCH_PORT}"
    echo "  Agent token: /etc/aulawatch/agent.token"
    echo "  Extension registered: /etc/linux-ad-gpo/extensions.d/aulawatch.json"

    if [ "$SKIP_PRESET" = "0" ] && [ -x /opt/aulawatch/server/scripts/apply-classroom-preset.sh ]; then
        if [ "$APPLY_PRESET" = "1" ]; then
            /opt/aulawatch/server/scripts/apply-classroom-preset.sh --yes || true
        elif [ -t 0 ]; then
            /opt/aulawatch/server/scripts/apply-classroom-preset.sh || true
        fi
    fi
else
    echo "✘ aulawatch-server health check failed; inspect 'journalctl -u aulawatch-server -n 40'." >&2
    exit 1
fi
