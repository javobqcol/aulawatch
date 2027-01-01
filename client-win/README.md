# `aulawatch-agent-win` (Native Go Windows 10/11 Agent)

> **Status: Production-ready.** Verified live on Windows 10/11 with `-SplitSystem` (`AulaWatchSystemAgent` + `AulaWatchSessionAgent`), live FHD `win-mirror` + `SendInput`, Attention overlay, Exam Mode (`URLBlocklist` + `USBSTOR` + `Set-Disk -IsOffline` + startup self-heal), WebRTC Demo Broadcast, CoreAudio/WASAPI `mute_speakers`, and automatic `:8443` self-update via `AulaWatchUpdater`.

Zero-dependency, pure Go stdlib + Win32 agent compiled from Linux into a single **~6.9 MB** static executable (`aulawatch-agent-win.exe`).

## What Works
- **Heartbeat + active user + live JPEG capture** (DPI-aware `SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2)` + `GetDeviceCaps`, bilinear downscale, SHA-256 skip-if-unchanged).
- **Live in-session Remote Control (`win-mirror`)** over AulaWatch's single unified WSS `:8443` port — **Full HD**, Win32 `SendInput` mouse/wheel/keyboard (with `KEYEVENTF_UNICODE` for Spanish accents/`ñ`), **zero inbound firewall ports**, and **never disconnects the logged-in student** on Windows 10/11 client editions. *(Legacy `win-rdp` via `guacd` remains available as fallback.)*
- **Attention fullscreen overlay** (topmost, updates live, exits cleanly).
- **Exam Mode** (`HKLM` + `HKCU` Chrome/Edge allowlist policies + `taskkill /F` + clean revert on exit).
- **Instant broadcast messages** (`MessageBoxW`) and **Open URL** (`http`/`https` validated, auto-`https://`).
- **Manual & scheduled logout warning** + clean `shutdown /l`, and **remote poweroff** (`shutdown /s /t 5 /f` with `ack_poweroff`).

## 1. Build (from Linux)

```bash
./client-win/build.sh
```

Output: `client-win/dist/aulawatch-agent-win.exe`

## 2. First-Time Install on Windows 10 / 11

Copy `aulawatch-agent-win.exe`, `install.ps1`, and (optionally) `ca.pem` into a folder on the Windows machine, then run PowerShell **as Administrator**:

```powershell
.\install.ps1 `
  -ServerUrl "https://10.10.0.10:8443" `
  -Token "<agent.token from /etc/aulawatch/agent.token>" `
  -CaCert ".\ca.pem" `
  -Lang "es"
```

*(For quick lab testing without copying `ca.pem`, pass `-InsecureSkipVerify`.)*

## 3. Fast Remote Update (Optional OpenSSH Server on Windows)

For lab testing or quick updates without walking to the PC, enable Windows' built-in OpenSSH Server **once** in PowerShell **as Administrator**:

```powershell
Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0
Set-Service -Name sshd -StartupType Automatic; Start-Service sshd
```

Then update and restart the interactive session agent from Linux in **one command**:

```bash
./client-win/deploy-win.sh --host 10.10.0.115 --user estudiante
```

*(The script uploads `aulawatch-agent-win.exe.new`, stops `AulaWatchSessionAgent`, waits for the file handle to release, replaces the `.exe`, verifies SHA-256 with `certutil`, and restarts `AulaWatchSessionAgent` inside the user's interactive session — never in Session 0.)*

### Manual Update Fallback (over SSH)

```bash
scp client-win/dist/aulawatch-agent-win.exe <user>@<IP>:C:/ProgramData/AulaWatch/aulawatch-agent-win.exe.new
```

```cmd
schtasks /end /tn AulaWatchSessionAgent
taskkill /F /IM aulawatch-agent-win.exe
timeout /t 2 >nul
move /Y C:\ProgramData\AulaWatch\aulawatch-agent-win.exe.new C:\ProgramData\AulaWatch\aulawatch-agent-win.exe
certutil -hashfile C:\ProgramData\AulaWatch\aulawatch-agent-win.exe SHA256
schtasks /run /tn AulaWatchSessionAgent
```

> **Production tip for large Windows fleets:** Don't leave OpenSSH Server open on 30+ student PCs. Prefer deploying `install.ps1` via a Windows AD GPO / shared folder (`\\dc01\software`).

## Uninstall

```powershell
.\uninstall.ps1
```
