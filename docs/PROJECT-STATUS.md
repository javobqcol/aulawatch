# Project Status — `labwatch`

> **Purpose:** Single source of truth for resuming work seamlessly across machines (desktop ↔ laptop). Update this file at the end of every milestone or session.

- **Last updated:** 2026-12-30
- **Active milestone:** **v2.3.0 (`main` `c0cf17e`) + `dev` `win-mirror` VERIFIED LIVE on Spanish Windows 10 (`V2-WIN10`)** — Pure-stdlib bidirectional WSS `:8443` live mirror + Win32 `SendInput` relay (`KEYEVENTF_UNICODE` for accents/`ñ`), **zero freezes** (`_LockedWS` thread-safe `select.select` + `pending()` fix for OpenSSL `SSLSocket`), **crisp FHD capture** (`SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2)` + `GetDeviceCaps` + bilinear downscale + JPEG q`90`), and Guacamole `dispEl` scaling fix (`ResizeObserver`). **5/5 Go tests + 33/33 Python tests passing** (`6.9M` static `.exe`).
- **Next agreed milestone:** Promote `labwatch` `dev → main` (`v2.4.0`) and evaluate split `SYSTEM` service vs. session agent for locked-down student accounts (`HKLM`/`USBSTOR`).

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
