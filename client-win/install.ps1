# SPDX-License-Identifier: GPL-3.0-or-later
# Installs labwatch-agent-win.exe on Windows 10/11 and registers a per-user logon task.
param(
    [Parameter(Mandatory=$true)][string]$ServerUrl,
    [Parameter(Mandatory=$true)][string]$Token,
    [string]$CaCert = "",
    [string]$Lang = "es",
    [switch]$InsecureSkipVerify
)

$ErrorActionPreference = "Stop"
$InstallDir = "$env:ProgramData\LabWatch"
$ExeDest = Join-Path $InstallDir "labwatch-agent-win.exe"
$CfgDest = Join-Path $InstallDir "agent.json"
$TaskName = "LabWatchSessionAgent"

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -Force -Path (Join-Path $PSScriptRoot "labwatch-agent-win.exe") -Destination $ExeDest

$CaDest = ""
if ($CaCert -and (Test-Path $CaCert)) {
    $CaDest = Join-Path $InstallDir "ca.pem"
    Copy-Item -Force -Path $CaCert -Destination $CaDest
}

$cfg = [ordered]@{
    server_url           = $ServerUrl.TrimEnd("/")
    token                = $Token.Trim()
    ca_cert              = $CaDest
    insecure_skip_verify = [bool]$InsecureSkipVerify
    poll_sec             = 4
    lang                 = $Lang
}
$cfg | ConvertTo-Json | Set-Content -Encoding UTF8 -Path $CfgDest

# Restrict agent.json ACL to Administrators + SYSTEM + Users read (hide from edits)
icacls $InstallDir /inheritance:r /grant:r "SYSTEM:(OI)(CI)F" "Administrators:(OI)(CI)F" "Users:(OI)(CI)RX" | Out-Null

$action = New-ScheduledTaskAction -Execute $ExeDest -Argument "--config `"$CfgDest`""
$trigger = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -GroupId "BUILTIN\Users" -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)

Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction SilentlyContinue
Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings | Out-Null
Start-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue

Write-Host "OK: LabWatch Windows Agent installed and scheduled ($TaskName)." -ForegroundColor Green
