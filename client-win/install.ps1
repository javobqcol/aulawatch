# SPDX-License-Identifier: GPL-3.0-or-later
# Installs aulawatch-agent-win.exe on Windows 10/11 and registers a per-user logon task.
param(
    [Parameter(Mandatory=$true)][string]$ServerUrl,
    [Parameter(Mandatory=$true)][string]$Token,
    [string]$CaCert = "",
    [string]$Lang = "es",
    [switch]$InsecureSkipVerify,
    [switch]$SplitSystem
)

$ErrorActionPreference = "Stop"
$InstallDir = "$env:ProgramData\AulaWatch"
$ExeDest = Join-Path $InstallDir "aulawatch-agent-win.exe"
$CfgDest = Join-Path $InstallDir "agent.json"
$TaskName = "AulaWatchSessionAgent"

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -Force -Path (Join-Path $PSScriptRoot "aulawatch-agent-win.exe") -Destination $ExeDest

$CaDest = ""
if ($CaCert -and (Test-Path $CaCert)) {
    $CaDest = Join-Path $InstallDir "ca.pem"
    Copy-Item -Force -Path $CaCert -Destination $CaDest
    try {
        Import-Certificate -FilePath $CaDest -CertStoreLocation Cert:\LocalMachine\Root -ErrorAction SilentlyContinue | Out-Null
    } catch {}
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

$sessionArg = "--config `"$CfgDest`""
if ($SplitSystem) {
    $sessionArg = "--config `"$CfgDest`" --mode session"
    $SysTaskName = "AulaWatchSystemAgent"
    $sysAction = New-ScheduledTaskAction -Execute $ExeDest -Argument "--config `"$CfgDest`" --mode system"
    $sysTrigger = New-ScheduledTaskTrigger -AtStartup
    $sysPrincipal = New-ScheduledTaskPrincipal -UserId "S-1-5-18" -LogonType ServiceAccount -RunLevel Highest
    $sysSettings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
    Unregister-ScheduledTask -TaskName $SysTaskName -Confirm:$false -ErrorAction SilentlyContinue
    Register-ScheduledTask -TaskName $SysTaskName -Action $sysAction -Trigger $sysTrigger -Principal $sysPrincipal -Settings $sysSettings -ErrorAction Stop | Out-Null
    Start-ScheduledTask -TaskName $SysTaskName -ErrorAction SilentlyContinue
    Write-Host "OK: Elevated SYSTEM task scheduled ($SysTaskName)." -ForegroundColor Green
}

$action = New-ScheduledTaskAction -Execute $ExeDest -Argument $sessionArg
$trigger = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -GroupId "S-1-5-32-545" -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)

Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction SilentlyContinue
Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -ErrorAction Stop | Out-Null
Start-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue
if (-not (Get-Process -Name "aulawatch-agent-win" -ErrorAction SilentlyContinue)) {
    Start-Process -FilePath $ExeDest -ArgumentList "--config `"$CfgDest`""
}

Write-Host "OK: AulaWatch Windows Agent installed and scheduled ($TaskName)." -ForegroundColor Green
