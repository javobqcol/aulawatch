# SPDX-License-Identifier: GPL-3.0-or-later
import json
import socket
import struct
import threading
import unittest

from server.app.mirror_relay import MirrorRelay
from server.app.remote import RemoteSessionManager, read_ws_frame


def _encode_client_masked(payload: bytes, opcode: int = 0x1) -> bytes:
    mask = b"\x12\x34\x56\x78"
    hdr = bytearray([0x80 | (opcode & 0x0F)])
    n = len(payload)
    if n < 126:
        hdr.append(0x80 | n)
    else:
        hdr.append(0x80 | 126)
        hdr.extend(struct.pack("!H", n))
    hdr.extend(mask)
    masked = bytes(b ^ mask[i & 3] for i, b in enumerate(payload))
    return bytes(hdr) + masked


class TestMirrorRelay(unittest.TestCase):
    def test_remote_manager_mirror_ticket(self) -> None:
        mgr = RemoteSessionManager()
        s = mgr.start_or_refresh(
            host="V2-WIN10",
            room_id="sala-1",
            actor="teacher1",
            host_ip="10.10.0.50",
            view_only=False,
            protocol="mirror",
        )
        self.assertEqual(s.protocol, "mirror")
        self.assertEqual(s.port, 0)
        self.assertIsNotNone(mgr.validate_agent_ticket(host="v2-win10", ticket_id=s.ticket_id, protocol="mirror"))
        self.assertIsNone(mgr.validate_agent_ticket(host="v2-win10", ticket_id="wrong", protocol="mirror"))
        self.assertIsNone(mgr.validate_agent_ticket(host="v2-win10", ticket_id=s.ticket_id, protocol="rdp"))

    def test_relay_forwards_jpeg_and_input(self) -> None:
        relay = MirrorRelay()
        a_srv, a_cli = socket.socketpair()
        v_srv, v_cli = socket.socketpair()
        t_a = threading.Thread(target=relay.pump_agent, args=("V2-WIN10", "t1", a_srv), daemon=True)
        t_v = threading.Thread(target=relay.pump_viewer, args=("V2-WIN10", "t1", v_srv), daemon=True)
        t_a.start()
        t_v.start()

        try:
            # Give both threads a moment to register
            import time
            time.sleep(0.05)

            # Agent -> Viewer binary JPEG frame
            jpeg = b"\xff\xd8\xff\xe0fakejpeg\xff\xd9"
            a_cli.sendall(_encode_client_masked(jpeg, opcode=0x2))
            frame_v = read_ws_frame(v_cli)
            self.assertEqual(frame_v, (0x2, jpeg))

            # Viewer -> Agent JSON input event
            ev = json.dumps({"t": "down", "b": 0, "x": 0.4, "y": 0.6}).encode("utf-8")
            v_cli.sendall(_encode_client_masked(ev, opcode=0x1))
            frame_a = read_ws_frame(a_cli)
            self.assertEqual(frame_a, (0x1, ev))

            # Clean close
            a_cli.sendall(_encode_client_masked(b"", opcode=0x8))
            v_cli.sendall(_encode_client_masked(b"", opcode=0x8))
        finally:
            a_cli.close()
            v_cli.close()
            t_a.join(timeout=2)
            t_v.join(timeout=2)


if __name__ == "__main__":
    unittest.main()
