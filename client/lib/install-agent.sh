#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Installs aulawatch-agent on KDE Plasma 6 workstations (Arch, Fedora, Debian/Kubuntu, openSUSE)
# plugging exclusively into linux-ad-gpo Contract v1 *.d/ hooks.

payload_install_aulawatch_agent() {
    cat << EOF_LW_VARS
AULAWATCH_SERVER_URL="${SERVER_URL}"
AULAWATCH_CA_CERT="${CA_CERT:-/etc/linux-ad-gpo/ca.pem}"
EOF_LW_VARS

    cat << 'EOF_LW_BODY'
set -euo pipefail

_LW_H=$(cat /etc/hostname 2>/dev/null || uname -n | cut -d. -f1)
echo "[$_LW_H] ── Installing aulawatch-agent (Extension #1 on linux-ad-gpo Contract v1) ──"

# 1. Optional screen capture, Attention overlay & on-demand remote desktop packages (best-effort per distro/DE)
#    Skip KDE-specific packages (spectacle, krfb, xdg-desktop-portal-kde) on GNOME-only hosts.
_LW_IS_GNOME_ONLY=0
if command -v gnome-shell >/dev/null 2>&1 && ! command -v plasmashell >/dev/null 2>&1; then
    _LW_IS_GNOME_ONLY=1
fi
if command -v pacman >/dev/null 2>&1; then
    if [ "$_LW_IS_GNOME_ONLY" = "1" ]; then
        pacman -S --noconfirm --needed python-pillow tk >/dev/null 2>&1 || true
    else
        pacman -S --noconfirm --needed spectacle python-pillow tk krfb >/dev/null 2>&1 || true
    fi
elif command -v dnf >/dev/null 2>&1; then
    if [ "$_LW_IS_GNOME_ONLY" = "1" ]; then
        dnf install -y --skip-unavailable python3-pillow python3-tkinter >/dev/null 2>&1 || true
    else
        dnf install -y --skip-unavailable spectacle python3-pillow python3-tkinter krfb >/dev/null 2>&1 || true
    fi
elif command -v apt-get >/dev/null 2>&1; then
    if [ "$_LW_IS_GNOME_ONLY" = "1" ]; then
        dpkg -s python3-pil python3-tk >/dev/null 2>&1 || \
            DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -y -qq python3-pil python3-tk >/dev/null 2>&1 || true
    else
        dpkg -s kde-spectacle python3-pil python3-tk krfb xdg-desktop-portal xdg-desktop-portal-kde >/dev/null 2>&1 || \
            DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -y -qq kde-spectacle python3-pil python3-tk krfb xdg-desktop-portal xdg-desktop-portal-kde >/dev/null 2>&1 || true
    fi
elif command -v zypper >/dev/null 2>&1; then
    if [ "$_LW_IS_GNOME_ONLY" = "1" ]; then
        zypper --non-interactive install --no-recommends python3-Pillow python3-tk >/dev/null 2>&1 || true
    else
        zypper --non-interactive install --no-recommends spectacle python3-Pillow python3-tk krfb >/dev/null 2>&1 || true
    fi
fi

# 2. Extract modular Python agent package
if [ ! -r /tmp/aulawatch-agent.tar.gz ]; then
    echo "[$_LW_H] ERROR: /tmp/aulawatch-agent.tar.gz not uploaded." >&2
    exit 1
fi
install -d -m 0755 /usr/local/lib/aulawatch /etc/aulawatch /run/aulawatch /run/aulawatch/xdg
rm -rf /usr/local/lib/aulawatch/agent
tar -C /usr/local/lib/aulawatch -xzf /tmp/aulawatch-agent.tar.gz
chmod -R a+rX /usr/local/lib/aulawatch/agent

# 2b. Optional GNOME Shell Wayland capture micro-extension (only when gnome-shell is present)
if command -v gnome-shell >/dev/null 2>&1 && [ -d /usr/local/lib/aulawatch/agent/gnome_extension ]; then
    install -d -m 0755 /usr/share/gnome-shell/extensions/aulawatch-capture@aulawatch
    install -m 0644 -o root -g root /usr/local/lib/aulawatch/agent/gnome_extension/metadata.json \
        /usr/share/gnome-shell/extensions/aulawatch-capture@aulawatch/metadata.json
    install -m 0644 -o root -g root /usr/local/lib/aulawatch/agent/gnome_extension/extension.js \
        /usr/share/gnome-shell/extensions/aulawatch-capture@aulawatch/extension.js
    install -d -m 0755 /etc/linux-ad-gpo/gnome-extensions.d
    printf 'aulawatch-capture@aulawatch\n' > /etc/linux-ad-gpo/gnome-extensions.d/20-aulawatch.list
    chmod 0644 /etc/linux-ad-gpo/gnome-extensions.d/20-aulawatch.list
fi

# 3. Root-only agent token (0600 — never readable by students!) & agent.conf
if [ -r /tmp/aulawatch-agent.token ]; then
    install -m 0600 -o root -g root /tmp/aulawatch-agent.token /etc/aulawatch/agent.token
fi

cat > /etc/aulawatch/agent.conf << EOF_ACONF
SERVER_URL="${AULAWATCH_SERVER_URL}"
CA_CERT="${AULAWATCH_CA_CERT}"
TOKEN_FILE="/etc/aulawatch/agent.token"
RUN_DIR="/run/aulawatch"
CORE_RUN_DIR="/run/linux-ad-gpo"
MERGE_FIREFOX_BIN="/usr/local/bin/linux-ad-gpo-merge-firefox"
EOF_ACONF
chmod 0644 /etc/aulawatch/agent.conf

# 4. Runtime directories (tmpfiles.d)
cat > /etc/tmpfiles.d/aulawatch-client.conf << 'EOF_TMPF'
d /run/aulawatch 0755 root root -
d /run/aulawatch/xdg 0755 root root -
EOF_TMPF
systemd-tmpfiles --create /etc/tmpfiles.d/aulawatch-client.conf >/dev/null 2>&1 || mkdir -p /run/aulawatch/xdg

# 5. CLI wrappers
cat > /usr/local/bin/aulawatch-heartbeat << 'EOF_HB_BIN'
#!/usr/bin/env bash
export PYTHONPATH="/usr/local/lib/aulawatch"
exec python3 -m agent.heartbeat "$@"
EOF_HB_BIN
chmod 0755 /usr/local/bin/aulawatch-heartbeat

cat > /usr/local/bin/aulawatch-check-usb << 'EOF_USB_BIN'
#!/usr/bin/env bash
export PYTHONPATH="/usr/local/lib/aulawatch"
exec python3 -m agent.heartbeat --check-usb
EOF_USB_BIN
chmod 0755 /usr/local/bin/aulawatch-check-usb

cat > /usr/local/bin/aulawatch-session-agent << 'EOF_SA_BIN'
#!/usr/bin/env bash
export PYTHONPATH="/usr/local/lib/aulawatch"
exec python3 -m agent.session_agent "$@"
EOF_SA_BIN
chmod 0755 /usr/local/bin/aulawatch-session-agent

# 6. Contract v1 Hook #1: XDG layer registered at priority 20 (overrides 50-core.conf in exam/attention)
install -d -m 0755 /etc/linux-ad-gpo/xdg-layers.d
cat > /etc/linux-ad-gpo/xdg-layers.d/20-aulawatch.conf << 'EOF_XDG_LW'
/run/aulawatch/xdg/${USER}
EOF_XDG_LW
chmod 0644 /etc/linux-ad-gpo/xdg-layers.d/20-aulawatch.conf

# 7. Contract v1 Hook #4: Polkit USB rule at priority 20 (delegates NOT_HANDLED to 49-linux-ad-gpo-usb.rules in normal mode)
install -d -m 0755 /etc/polkit-1/rules.d
cat > /etc/polkit-1/rules.d/20-aulawatch-usb.rules << 'EOF_POLKIT_LW'
// aulawatch Contract v1 — blocks USB storage mounts during Exam / Attention Mode.
// Returns NOT_HANDLED in Normal Mode to delegate cleanly to 49-linux-ad-gpo-usb.rules.
polkit.addRule(function(action, subject) {
    if (action.id === "org.freedesktop.udisks2.filesystem-mount" ||
        action.id === "org.freedesktop.udisks2.filesystem-mount-system" ||
        action.id === "org.freedesktop.udisks2.filesystem-mount-other-seat") {
        if (!subject.user || subject.user === "root") {
            return polkit.Result.NOT_HANDLED;
        }
        try {
            polkit.spawn(["/usr/local/bin/aulawatch-check-usb"]);
            return polkit.Result.NOT_HANDLED;
        } catch (e) {
            return polkit.Result.NO;
        }
    }
    return polkit.Result.NOT_HANDLED;
});
EOF_POLKIT_LW
chmod 0644 /etc/polkit-1/rules.d/20-aulawatch-usb.rules

# 8. Systemd system units (root heartbeat & hook sync — runs even at SDDM login screen)
cat > /etc/systemd/system/aulawatch-heartbeat.service << 'EOF_HB_SVC'
[Unit]
Description=AulaWatch System Heartbeat, Screen Upload & Contract v1 Hooks
After=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/local/bin/aulawatch-heartbeat
TimeoutStartSec=15
EOF_HB_SVC

cat > /etc/systemd/system/aulawatch-heartbeat.timer << 'EOF_HB_TMR'
[Unit]
Description=Run AulaWatch System Heartbeat every 4 seconds

[Timer]
OnBootSec=5s
OnUnitActiveSec=4s
AccuracySec=1s
Unit=aulawatch-heartbeat.service

[Install]
WantedBy=timers.target
EOF_HB_TMR

# 9. Systemd user units (Plasma 6 clean logout rule: PartOf ONLY on timer, NEVER on service!)
install -d -m 0755 /etc/systemd/user /etc/systemd/user/graphical-session.target.wants

cat > /etc/systemd/user/aulawatch-agent.service << 'EOF_UA_SVC'
[Unit]
Description=AulaWatch Graphical Session Capture & Attention Agent

[Service]
Type=oneshot
ExecStart=/usr/local/bin/aulawatch-session-agent
TimeoutStartSec=12
EOF_UA_SVC

cat > /etc/systemd/user/aulawatch-agent.timer << 'EOF_UA_TMR'
[Unit]
Description=Run AulaWatch Graphical Session Agent every 4 seconds
PartOf=graphical-session.target

[Timer]
OnActiveSec=3s
OnUnitActiveSec=4s
AccuracySec=1s
Unit=aulawatch-agent.service

[Install]
WantedBy=graphical-session.target
EOF_UA_TMR

ln -sf /etc/systemd/user/aulawatch-agent.timer /etc/systemd/user/graphical-session.target.wants/aulawatch-agent.timer

if command -v restorecon >/dev/null 2>&1; then
    restorecon -RF \
        /usr/local/lib/aulawatch \
        /usr/local/bin/aulawatch-heartbeat \
        /usr/local/bin/aulawatch-check-usb \
        /usr/local/bin/aulawatch-session-agent \
        /etc/aulawatch \
        /etc/linux-ad-gpo/xdg-layers.d/20-aulawatch.conf \
        /etc/polkit-1/rules.d/20-aulawatch-usb.rules >/dev/null 2>&1 || true
fi

systemctl daemon-reload
systemctl enable --now aulawatch-heartbeat.timer
systemctl start --no-block aulawatch-heartbeat.service >/dev/null 2>&1 || true

# 10. If firewalld is active (Fedora / openSUSE), allow on-demand VNC (5920/tcp) ONLY from AulaWatch server IP
_LW_SRV_HOST=$(printf '%s' "$AULAWATCH_SERVER_URL" | sed -E 's#^https?://([^/:]+).*#\1#')
if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
    if printf '%s' "$_LW_SRV_HOST" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$'; then
        _RULE="rule family=\"ipv4\" source address=\"${_LW_SRV_HOST}/32\" port port=\"5920\" protocol=\"tcp\" accept"
        firewall-cmd --add-rich-rule="$_RULE" >/dev/null 2>&1 || true
        firewall-cmd --permanent --add-rich-rule="$_RULE" >/dev/null 2>&1 || true
    fi
fi

echo "[$_LW_H] ✔ aulawatch-agent installed and wired into linux-ad-gpo Contract v1 hooks."
EOF_LW_BODY
}
