# SPDX-License-Identifier: GPL-3.0-or-later
"""Pure-stdlib bidirectional WebSocket relay for in-session live mirror + input control.

Allows an outbound agent WebSocket (e.g. Windows `labwatch-agent-win.exe` inside the
active user's desktop session) to stream JPEG frames to a teacher browser WebSocket
and receive normalized mouse/keyboard input events over labwatch's single HTTPS/WSS `:8443`
port — without opening inbound ports on the workstation and without disconnecting the user.
"""

from __future__ import annotations

import socket
import threading
import time
from typing import Callable

from .remote import encode_ws_frame, read_ws_frame


class _MirrorChannel:
    def __init__(self, key: tuple[str, str]) -> None:
        self.key = key
        self.lock = threading.Lock()
        self.agent_sock: socket.socket | None = None
        self.viewer_sock: socket.socket | None = None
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

    def attach_agent(self, host: str, ticket_id: str, sock: socket.socket) -> _MirrorChannel:
        ch = self._get_or_create(host, ticket_id)
        with ch.lock:
            old = ch.agent_sock
            ch.agent_sock = sock
        if old is not None and old is not sock:
            try:
                old.close()
            except OSError:
                pass
        return ch

    def attach_viewer(self, host: str, ticket_id: str, sock: socket.socket) -> _MirrorChannel:
        ch = self._get_or_create(host, ticket_id)
        with ch.lock:
            old = ch.viewer_sock
            ch.viewer_sock = sock
        if old is not None and old is not sock:
            try:
                old.close()
            except OSError:
                pass
        return ch

    def detach_agent(self, host: str, ticket_id: str, sock: socket.socket) -> None:
        key = (host.strip().upper(), ticket_id.strip())
        with self._lock:
            ch = self._channels.get(key)
        if ch is None:
            return
        with ch.lock:
            if ch.agent_sock is sock:
                ch.agent_sock = None
            empty = ch.agent_sock is None and ch.viewer_sock is None
        if empty:
            with self._lock:
                if self._channels.get(key) is ch:
                    self._channels.pop(key, None)

    def detach_viewer(self, host: str, ticket_id: str, sock: socket.socket) -> None:
        key = (host.strip().upper(), ticket_id.strip())
        with self._lock:
            ch = self._channels.get(key)
        if ch is None:
            return
        with ch.lock:
            if ch.viewer_sock is sock:
                ch.viewer_sock = None
            empty = ch.agent_sock is None and ch.viewer_sock is None
        if empty:
            with self._lock:
                if self._channels.get(key) is ch:
                    self._channels.pop(key, None)

    def _send_to_peer(self, peer: socket.socket | None, opcode: int, payload: bytes) -> bool:
        if peer is None:
            return True  # Peer not attached yet; drop frame silently.
        try:
            peer.sendall(encode_ws_frame(payload, opcode=opcode))
            return True
        except OSError:
            return False

    def pump_agent(
        self,
        host: str,
        ticket_id: str,
        sock: socket.socket,
        *,
        on_activity: Callable[[], None] | None = None,
    ) -> None:
        """Read JPEG/meta frames from the agent WS and forward them to the attached viewer WS."""
        ch = self.attach_agent(host, ticket_id, sock)
        last_touch = 0.0
        try:
            sock.settimeout(30.0)
            while True:
                frame = read_ws_frame(sock, max_payload=2 * 1024 * 1024)
                if frame is None:
                    break
                opcode, payload = frame
                if opcode == 0x8:  # Close
                    break
                if opcode == 0x9:  # Ping
                    try:
                        sock.sendall(encode_ws_frame(payload, opcode=0xA))
                    except OSError:
                        break
                    continue
                if opcode in (0x1, 0x2):
                    with ch.lock:
                        viewer = ch.viewer_sock
                    if viewer is not None:
                        self._send_to_peer(viewer, opcode, payload)
                    now = time.time()
                    if on_activity and (now - last_touch) >= 5.0:
                        last_touch = now
                        on_activity()
        finally:
            self.detach_agent(host, ticket_id, sock)
            try:
                sock.close()
            except OSError:
                pass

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
        ch = self.attach_viewer(host, ticket_id, sock)
        last_touch = 0.0
        try:
            sock.settimeout(30.0)
            while True:
                frame = read_ws_frame(sock, max_payload=64 * 1024)
                if frame is None:
                    break
                opcode, payload = frame
                if opcode == 0x8:  # Close
                    break
                if opcode == 0x9:  # Ping
                    try:
                        sock.sendall(encode_ws_frame(payload, opcode=0xA))
                    except OSError:
                        break
                    continue
                if opcode == 0x1 and not view_only:
                    with ch.lock:
                        agent = ch.agent_sock
                    if agent is not None:
                        self._send_to_peer(agent, 0x1, payload)
                now = time.time()
                if on_activity and (now - last_touch) >= 5.0:
                    last_touch = now
                    on_activity()
        finally:
            self.detach_viewer(host, ticket_id, sock)
            try:
                sock.close()
            except OSError:
                pass
