# SPDX-License-Identifier: GPL-3.0-or-later
$ErrorActionPreference = "SilentlyContinue"
$TaskName = "AulaWatchSessionAgent"
$InstallDir = "$env:ProgramData\AulaWatch"

Stop-ScheduledTask -TaskName $TaskName
Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false
Get-Process -Name "aulawatch-agent-win" | Stop-Process -Force
Remove-Item -Recurse -Force -Path $InstallDir
Write-Host "OK: AulaWatch Windows Agent removed." -ForegroundColor Green
