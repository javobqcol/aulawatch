# SPDX-License-Identifier: GPL-3.0-or-later
$ErrorActionPreference = "SilentlyContinue"
$TaskName = "LabWatchSessionAgent"
$InstallDir = "$env:ProgramData\LabWatch"

Stop-ScheduledTask -TaskName $TaskName
Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false
Get-Process -Name "labwatch-agent-win" | Stop-Process -Force
Remove-Item -Recurse -Force -Path $InstallDir
Write-Host "OK: LabWatch Windows Agent removed." -ForegroundColor Green
