# `labwatch-agent-win` (Native Go Windows 10/11 Agent)

Zero-dependency, pure Go + Win32 GDI agent compiled from Linux into a single **~6.8 MB** static executable (`labwatch-agent-win.exe`).

## Build (from Arch/Linux)

```bash
./client-win/build.sh
```

Output: `client-win/dist/labwatch-agent-win.exe`

## Install on Windows 10 / 11

Copy `labwatch-agent-win.exe`, `install.ps1`, and (optionally) `ca.pem` into a folder on the Windows machine, then run PowerShell **as Administrator**:

```powershell
.\install.ps1 `
  -ServerUrl "https://10.10.0.10:8443" `
  -Token "<agent.token from /etc/labwatch/agent.token>" `
  -CaCert ".\ca.pem" `
  -Lang "es"
```

*(For quick lab testing without copying `ca.pem`, pass `-InsecureSkipVerify`.)*

## What works in v0.1.0-win MVP
- Heartbeat + live JPEG screen capture (pure Win32 GDI, `800px q68` grid / `1280px q80` focus, SHA-256 skip-if-unchanged).
- Instant broadcast messages (topmost `MessageBoxW`) and Open URL (`http`/`https` validated).
- Manual & scheduled logout warning + clean `shutdown /l`.
- Remote poweroff (`shutdown /s /t 5 /f` with `ack_poweroff`).
- Reports `remote_backend: "win-rdp"` (ready for `guacd` RDP integration).

## Uninstall

```powershell
.\uninstall.ps1
```
