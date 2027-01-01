//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// CheckAndApplySelfUpdate compares the running executable SHA-256 against the server's
// latest published binary on :8443. Returns true if an update was staged and the agent
// should exit so the detached helper can swap and restart the scheduled task.
func CheckAndApplySelfUpdate(api *APIClient, taskName string) bool {
	latest, err := api.FetchWinLatest()
	if err != nil || latest == nil || !latest.OK {
		return false
	}
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	localSHA, err := sha256File(exePath)
	if err != nil || !needsSelfUpdate(localSHA, latest.SHA256) {
		return false
	}

	data, err := api.DownloadWinBinary(latest.DownloadPath)
	if err != nil || len(data) == 0 {
		logErr("self-update download: " + fmt.Sprint(err))
		return false
	}
	if sha256Bytes(data) != latest.SHA256 {
		logErr("self-update aborted: SHA-256 mismatch")
		return false
	}
	tmpPath := exePath + ".new"
	if err := os.WriteFile(tmpPath, data, 0o755); err != nil {
		logErr("self-update write (non-writable dir?): " + err.Error())
		return false
	}

	// Kill all running instances (both system and session tasks in -SplitSystem mode)
	// so Windows releases the executable file lock before move /Y, then restart both tasks.
	cmdStr := fmt.Sprintf(
		"ping -n 2 127.0.0.1 >nul & taskkill /F /IM aulawatch-agent-win.exe >nul 2>&1 & ping -n 2 127.0.0.1 >nul & move /Y \"%s\" \"%s\" && (schtasks /run /tn \"AulaWatchSystemAgent\" >nul 2>&1 & schtasks /run /tn \"AulaWatchSessionAgent\" >nul 2>&1)",
		tmpPath, exePath,
	)
	cmd := exec.Command("cmd.exe", "/c", cmdStr)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		logErr("self-update helper start: " + err.Error())
		return false
	}
	logErr(fmt.Sprintf("self-update staged (%s -> %s), restarting task %s", localSHA[:12], latest.SHA256[:12], taskName))
	return true
}
