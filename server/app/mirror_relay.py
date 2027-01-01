# SPDX-License-Identifier: GPL-3.0-or-later
"""Pure-stdlib bidirectional WebSocket relay for in-session live mirror + input control.

Allows an outbound agent WebSocket (e.g. Windows `aulawatch-agent-win.exe` inside the
active user's desktop session) to stream JPEG frames to a teacher browser WebSocket
and receive normalized mouse/keyboard input events over aulawatch's single HTTPS/WSS `:8443`
port — without opening inbound ports on the workstation and without disconnecting the user.

Note on TLS thread-safety: Python's `ssl.SSLSocket` is NOT safe for concurrent
`recv()` and `sendall()` calls from different threads (`[SSL: RECORD_LAYER_FAILURE]`).
Every socket is wrapped in `_LockedWS`, which uses `select.select` + `pending()`
so the per-socket lock is only held when bytes are actually ready to read or write.
"""

from __future__ import annotations

import select
import socket
import threading
import time
from typing import Callable

from .remote import encode_ws_frame, read_ws_frame


class _LockedWS:
    """Thread-safe wrapper around a TCP or TLS WebSocket."""

    def __init__(self, sock: socket.socket) -> None:
        self.sock = sock
        self.lock = threading.Lock()
        self.closed = False

    def send_frame(self, opcode: int, payload: bytes) -> bool:
        frame = encode_ws_frame(payload, opcode=opcode)
        with self.lock:
            if self.closed:
                return False
            try:
                self.sock.settimeout(5.0)
                self.sock.sendall(frame)
                return True
            except OSError:
                return False

    def read_frame_if_ready(self, *, max_payload: int, wait_sec: float = 0.05) -> tuple[bool, tuple[int, bytes] | None]:
        """Return (had_data, frame_or_none). If (True, None), peer closed or errored."""
        with self.lock:
            if self.closed:
                return True, None
            has_pending = False
            if hasattr(self.sock, "pending"):
                try:
                    has_pending = bool(self.sock.pending() > 0)
                except OSError:
                    return True, None
        if not has_pending:
            try:
                readable, _, _ = select.select([self.sock], [], [], wait_sec)
            except (OSError, ValueError):
                return True, None
            if not readable:
                return False, None
        with self.lock:
            if self.closed:
                return True, None
            try:
                self.sock.settimeout(5.0)
                frame = read_ws_frame(self.sock, max_payload=max_payload)
                return True, frame
            except OSError:
                return True, None

    def close(self) -> None:
        with self.lock:
            if self.closed:
                return
            self.closed = True
            try:
                self.sock.close()
            except OSError:
                pass


class _MirrorChannel:
    def __init__(self, key: tuple[str, str]) -> None:
        self.key = key
        self.lock = threading.Lock()
        self.agent: _LockedWS | None = None
        self.viewer: _LockedWS | None = None
        self.created_at = time.time()


class MirrorRelay:
    """Thread-safe pairing registry linking one agent WS and one viewer WS per (host, ticket_id)."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._channels: dict[tuple[str, str], _MirrorChannel] = {}

    def _get_or_create(self, host: str, ticket_id: str) -> _MirrorChannel:
        key = (host.strip().upper(), ticket_id.strip())
        with self._lock:
            ch = self._channels.get(key)
            if ch is None:
                ch = _MirrorChannel(key)
                self._channels[key] = ch
            return ch

    def _attach(self, host: str, ticket_id: str, role: str, sock: socket.socket) -> tuple[_MirrorChannel, _LockedWS]:
        ws = _LockedWS(sock)
        ch = self._get_or_create(host, ticket_id)
        with ch.lock:
            old = getattr(ch, role)
            setattr(ch, role, ws)
        if old is not None:
            old.close()
        return ch, ws

    def _detach(self, host: str, ticket_id: str, role: str, ws: _LockedWS) -> None:
        key = (host.strip().upper(), ticket_id.strip())
        with self._lock:
            ch = self._channels.get(key)
        if ch is None:
            return
        with ch.lock:
            if getattr(ch, role) is ws:
                setattr(ch, role, None)
            empty = ch.agent is None and ch.viewer is None
        if empty:
            with self._lock:
                if self._channels.get(key) is ch:
                    self._channels.pop(key, None)

    def pump_agent(
        self,
        host: str,
        ticket_id: str,
        sock: socket.socket,
        *,
        on_activity: Callable[[], None] | None = None,
    ) -> None:
        """Read JPEG/meta frames from the agent WS and forward them to the attached viewer WS."""
        ch, ws = self._attach(host, ticket_id, "agent", sock)
        last_touch = time.time()
        last_rx = last_touch
        try:
            while True:
                ready, frame = ws.read_frame_if_ready(max_payload=4 * 1024 * 1024, wait_sec=0.05)
                now = time.time()
                if not ready:
                    if (now - last_rx) > 35.0:
                        break
                    continue
                if frame is None:
                    break
                last_rx = now
                opcode, payload = frame
                if opcode == 0x8:  # Close
                    break
                if opcode == 0x9:  # Ping
                    if not ws.send_frame(0xA, payload):
                        break
                    continue
                if opcode in (0x1, 0x2):
                    with ch.lock:
                        viewer = ch.viewer
                    if viewer is not None:
                        viewer.send_frame(opcode, payload)
                    if on_activity and (now - last_touch) >= 5.0:
                        last_touch = now
                        on_activity()
        finally:
            self._detach(host, ticket_id, "agent", ws)
            ws.close()

    def pump_viewer(
        self,
        host: str,
        ticket_id: str,
        sock: socket.socket,
        *,
        view_only: bool = False,
        on_activity: Callable[[], None] | None = None,
    ) -> None:
        """Read input JSON events from the teacher browser WS and forward them to the agent WS."""
        ch, ws = self._attach(host, ticket_id, "viewer", sock)
        last_touch = time.time()
        last_rx = last_touch
        try:
            while True:
                ready, frame = ws.read_frame_if_ready(max_payload=64 * 1024, wait_sec=0.05)
                now = time.time()
                if not ready:
                    if (now - last_rx) > 60.0:
                        break
                    continue
                if frame is None:
                    break
                last_rx = now
                opcode, payload = frame
                if opcode == 0x8:  # Close
                    break
                if opcode == 0x9:  # Ping
                    if not ws.send_frame(0xA, payload):
                        break
                    continue
                if opcode == 0x1 and not view_only:
                    with ch.lock:
                        agent = ch.agent
                    if agent is not None:
                        agent.send_frame(0x1, payload)
                if on_activity and (now - last_touch) >= 5.0:
                    last_touch = now
                    on_activity()
        finally:
            self._detach(host, ticket_id, "viewer", ws)
            ws.close()
