# Project Status — `labwatch`

> **Purpose:** Single source of truth for resuming work seamlessly across machines (desktop ↔ laptop). Update this file at the end of every milestone or session.

- **Last updated:** 2026-12-28
- **Active milestone:** **v2.3.0 Released (`main` `c0cf17e`) + `dev` (`bc04770`)** — Native Go Windows 10/11 agent (`client-win/`, pure stdlib, `6.9M` static `.exe`, zero external Go deps) **verified live on Spanish Windows 10 (`V2-WIN10`, joined to `ad.qlman.internal`)**: heartbeat + IP + active user, live JPEG (`CreateDIBSection` + `GdiFlush`), Message, Open URL (auto-`https://`), Poweroff, Attention fullscreen overlay, Exam Mode (`HKLM`+`HKCU` Chrome/Edge policies + `taskkill /F` + clean revert), and RDP via `guacd` (locale-independent firewall rule + `S-1-5-32-555` SID + `TermService`). **4/4 Go tests + 31/31 Python tests passing**.
- **Next agreed milestone (PRIORITY #1):** **Windows live session control (without kicking the student off):** Native Windows 10/11 RDP is single-session, so logging in as `labwatch` disconnects `601-01` — useless for classroom help. Replace/supplement `win-rdp` with a **live in-session mirror + `SendInput` relay** inside `labwatch-agent-win.exe` over WSS `:8443` (same pattern as AnyDesk/RustDesk/Veyon). Also fix Guacamole `dispEl` scaling (`maxWidth`/`maxHeight` + `ResizeObserver`) in `server/portal/app.js`. Then split elevated `SYSTEM` service vs. session agent if needed for locked-down student accounts (`HKLM`/`USBSTOR`), and promote `dev → main`.

---

## Roadmap & Progress

| Milestone | Scope | Status |
|---|---|---|
| **Hito 0** | Governance, Git continuity (`AGENTS.md`, `PROJECT-STATUS.md`), `ARCHITECTURE.md`, `LICENSE`, starter CI | **Done** (`be4da84`) |
| **Hito 4** | `server/`: Unified HTTPS `:8443` server (`labwatch-server`), `core_client.py` (Contract v1), Multi-Room isolation (`rooms.json` by OU/prefix/all), direct AD LDAPS/StartTLS Teacher Portal (EN/ES), RAM `tmpfs` screens, WoL, AD-confirmed poweroff, Debian 13 installer (`server/install.sh`), tests | **Done** (`4e4a833`, live on `v2-dc01`) |
| **Hito 5** | `client/`: Multi-distro `deploy.sh` + modular `client/agent/` wired into all 5 `linux-ad-gpo` `*.d/` hooks (XDG layer, Chrome/Brave/Edge/Firefox, `konsole.labwatch`, Polkit USB, `inventory.d/labwatch.json`), Focus Turbo-FPS wide HD zoom, 2/3/4/5 column selector, checkbox multi-select batch actions, SVG icon buttons, safe opt-in `apply-classroom-preset.sh` + bilingual `README` v2.0.0 + tests | **Done** (verified live 4/4 distros + 8/8 tests) |

---

## Verification Commands

```bash
find server client -name '*.sh' -exec bash -n {} +
find server client tests -name '*.py' -exec python3 -m py_compile {} +
node --check server/portal/app.js
python3 -m unittest discover -s tests -v
```
