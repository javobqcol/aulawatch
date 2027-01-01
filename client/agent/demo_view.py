# SPDX-License-Identifier: GPL-3.0-or-later
"""On-demand fullscreen kiosk browser launcher for AulaWatch Demo Mode (WHEP viewer)."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path
from typing import Any
from urllib.parse import urlencode

DEMO_DIRECTIVE_FILE = "aulawatch-demo.json"
DEMO_UNIT = "aulawatch-demo.service"

CHROMIUM_BINS: tuple[str, ...] = (
    "chromium",
    "chromium-browser",
    "google-chrome",
    "google-chrome-stable",
    "brave",
    "brave-browser",
    "msedge",
    "microsoft-edge",
)


def build_demo_viewer_url(server_url: str, directive: dict[str, Any]) -> str:
    stream = str(directive.get("stream") or "").strip()
    token = str(directive.get("view_token") or "").strip()
    started_by = str(directive.get("started_by") or "").strip()
    if not server_url or not stream or not token:
        return ""
    params: dict[str, str] = {"stream": stream, "token": token}
    if started_by:
        params["by"] = started_by
    return f"{server_url.rstrip('/')}/demo-viewer.html?{urlencode(params)}"


def pick_kiosk_browser_cmd(url: str, profile_dir: Path | None = None) -> list[str]:
    """Select the first installed browser for fullscreen WHEP kiosk playback.

    Always uses an isolated profile directory so Chromium/Firefox does NOT hand off
    to an already-running user browser and exit immediately (which would make
    aulawatch-demo.service look stopped and respawn a new window every 5s).
    """
    for name in CHROMIUM_BINS:
        path = shutil.which(name)
        if path:
            cmd = [
                path,
                f"--app={url}",
                "--kiosk",
                "--no-first-run",
                "--no-default-browser-check",
                "--disable-infobars",
                "--autoplay-policy=no-user-gesture-required",
                "--disable-session-crashed-bubble",
            ]
            if profile_dir is not None:
                cmd.append(f"--user-data-dir={profile_dir}")
            return cmd
    for ff_name in ("firefox", "firefox-esr", "librewolf"):
        ff_path = shutil.which(ff_name)
        if ff_path:
            cmd = [ff_path, "--kiosk", url]
            if profile_dir is not None:
                cmd = [ff_path, "--no-remote", "--profile", str(profile_dir), "--kiosk", url]
            return cmd
    return []


def _read_demo_directive(rt_dir: Path) -> dict[str, Any]:
    p = rt_dir / DEMO_DIRECTIVE_FILE
    if not p.is_file() or p.is_symlink():
        return {"active": False}
    try:
        data = json.loads(p.read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {"active": False}
    except Exception:
        return {"active": False}


def sync_demo_view(rt_dir: Path, server_url: str) -> bool:
    """Start/stop the fullscreen WHEP kiosk viewer in its own systemd --user transient unit."""
    directive = _read_demo_directive(rt_dir)
    active = bool(directive.get("active"))
    systemctl = shutil.which("systemctl")
    systemd_run = shutil.which("systemd-run")
    if not systemctl or not systemd_run:
        return False

    is_running = (
        subprocess.run(
            [systemctl, "--user", "is-active", "--quiet", DEMO_UNIT],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3, check=False,
        ).returncode == 0
    )

    if not active:
        if is_running:
            subprocess.run(
                [systemctl, "--user", "stop", DEMO_UNIT],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=5, check=False,
            )
        return False

    url = build_demo_viewer_url(server_url, directive)
    if not url:
        return False

    if is_running:
        return True

    profile_dir = rt_dir / "aulawatch-demo-profile"
    profile_dir.mkdir(parents=True, exist_ok=True)
    cmd_browser = pick_kiosk_browser_cmd(url, profile_dir=profile_dir)
    if not cmd_browser:
        return False

    subprocess.run(
        [systemctl, "--user", "reset-failed", DEMO_UNIT],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3, check=False,
    )
    cmd = [
        systemd_run,
        "--user",
        f"--unit={DEMO_UNIT}",
        "--collect",
        "--quiet",
        "--property=PartOf=graphical-session.target",
    ]
    for env_k in ("DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR"):
        if os.environ.get(env_k):
            cmd.append(f"--setenv={env_k}={os.environ[env_k]}")
    cmd.extend(["--", *cmd_browser])
    subprocess.run(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=5, check=False)
    return True
