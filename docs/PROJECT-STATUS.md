# Project Status — `aulawatch`

> **Purpose:** Single source of truth for resuming work seamlessly across machines (desktop ↔ laptop). Update this file at the end of every milestone or session.

- **Last updated:** 2026-12-31
- **Active milestone:** **v2.5.0 (`main` `8badd20`) + `dev` full project rename to `aulawatch` & Windows USB offline exam mode** — Renamed project cleanly end-to-end from `labwatch` to `aulawatch` (code, systemd services, Contract v1 `*.d/` hooks, Windows Go agent, tests, man page, and READMEs) to avoid collision with `labwatch.dev`. Includes Windows `Set-Disk -IsOffline` exam mode USB disconnect/restore. **7/7 Go tests + Windows `.exe` build + 33/33 Python tests passing**.
- **Next agreed milestone:** Test Windows `.exe` (`aulawatch-agent-win.exe` auto-update + `Set-Disk -IsOffline` in Exam Mode) on `V2-WIN10` and reinstall `aulawatch` on lab servers, then promote `dev → main`.

---

## Roadmap & Progress

| Milestone | Scope | Status |
|---|---|---|
| **Hito 0** | Governance, Git continuity (`AGENTS.md`, `PROJECT-STATUS.md`), `ARCHITECTURE.md`, `LICENSE`, starter CI | **Done** (`be4da84`) |
| **Hito 4** | `server/`: Unified HTTPS `:8443` server (`aulawatch-server`), `core_client.py` (Contract v1), Multi-Room isolation (`rooms.json` by OU/prefix/all), direct AD LDAPS/StartTLS Teacher Portal (EN/ES), RAM `tmpfs` screens, WoL, AD-confirmed poweroff, Debian 13 installer (`server/install.sh`), tests | **Done** (`4e4a833`, live on `v2-dc01`) |
| **Hito 5** | `client/`: Multi-distro `deploy.sh` + modular `client/agent/` wired into all 5 `linux-ad-gpo` `*.d/` hooks (XDG layer, Chrome/Brave/Edge/Firefox, `konsole.aulawatch`, Polkit USB, `inventory.d/aulawatch.json`), Focus Turbo-FPS wide HD zoom, 2/3/4/5 column selector, checkbox multi-select batch actions, SVG icon buttons, safe opt-in `apply-classroom-preset.sh` + bilingual `README` v2.0.0 + tests | **Done** (verified live 4/4 distros + 8/8 tests) |

---

## Future / Backlog

- **AulaWatch Standalone Mode (optional no-AD mode):** Both Linux and Windows agents are already domain-agnostic (HTTPS `:8443` + `agent.token`). Add an optional standalone server mode with local teacher accounts + heartbeat-only host inventory (with stale-host TTL cleanup) so AulaWatch can also run in labs without Active Directory / `linux-ad-gpo`.
- **Windows `mute_speakers`:** Implement CoreAudio/WASAPI speaker mute in `client-win/`.
- **Linux Exam Mode USB unmount:** Optionally run `udisksctl unmount` when entering Exam Mode if a USB drive was already mounted beforehand.

---

## Verification Commands

```bash
find server client -name '*.sh' -exec bash -n {} +
find server client tests -name '*.py' -exec python3 -m py_compile {} +
node --check server/portal/app.js
python3 -m unittest discover -s tests -v
```
