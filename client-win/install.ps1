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
# Write UTF-8 without BOM so JSON parsers never choke on PowerShell 5.1 output
$jsonText = $cfg | ConvertTo-Json
[System.IO.File]::WriteAllText($CfgDest, $jsonText, (New-Object System.Text.UTF8Encoding($false)))

# Restrict agent.json ACL using language-independent Well-Known SIDs
# (S-1-5-18=SYSTEM, S-1-5-32-544=Administrators, S-1-5-32-545=Users)
icacls $InstallDir /inheritance:r /grant:r "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F" "*S-1-5-32-545:(OI)(CI)RX" | Out-Null

$action = New-ScheduledTaskAction -Execute $ExeDest -Argument "--config `"$CfgDest`""
$trigger = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -GroupId "S-1-5-32-545" -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)

Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction SilentlyContinue
Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -ErrorAction Stop | Out-Null
Start-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue
if (-not (Get-Process -Name "labwatch-agent-win" -ErrorAction SilentlyContinue)) {
    Start-Process -FilePath $ExeDest -ArgumentList "--config `"$CfgDest`""
}

Write-Host "OK: LabWatch Windows Agent installed and scheduled ($TaskName)." -ForegroundColor Green
