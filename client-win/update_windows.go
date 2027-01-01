//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

	// Write a tiny transient batch script and run it from a separate SYSTEM scheduled task
	// ("AulaWatchUpdater") so it executes OUTSIDE AulaWatchSystemAgent's Job Object
	// (avoids Task Scheduler's IgnoreNew ignoring schtasks /run on a still-running task
	// and avoids schtasks /TR's 261-char limit).
	batPath := filepath.Join(filepath.Dir(exePath), "update.cmd")
	batBody := fmt.Sprintf(
		"@echo off\r\n"+
			"schtasks /end /tn AulaWatchSystemAgent >nul 2>&1\r\n"+
			"schtasks /end /tn AulaWatchSessionAgent >nul 2>&1\r\n"+
			"ping -n 2 127.0.0.1 >nul\r\n"+
			"taskkill /F /IM aulawatch-agent-win.exe >nul 2>&1\r\n"+
			"ping -n 2 127.0.0.1 >nul\r\n"+
			"move /Y \"%s\" \"%s\" >nul 2>&1\r\n"+
			"schtasks /run /tn AulaWatchSystemAgent >nul 2>&1\r\n"+
			"schtasks /run /tn AulaWatchSessionAgent >nul 2>&1\r\n"+
			"schtasks /delete /F /tn AulaWatchUpdater >nul 2>&1\r\n"+
			"del /F /Q \"%%~f0\" >nul 2>&1\r\n",
		tmpPath, exePath,
	)
	if err := os.WriteFile(batPath, []byte(batBody), 0o700); err != nil {
		logErr("self-update write helper script: " + err.Error())
		return false
	}
	create := exec.Command("schtasks", "/create", "/F", "/RU", "SYSTEM", "/RL", "HIGHEST", "/SC", "ONCE", "/ST", "00:00", "/TN", "AulaWatchUpdater", "/TR", fmt.Sprintf("\"%s\"", batPath))
	create.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := create.CombinedOutput(); err != nil {
		logErr("self-update create updater task: " + err.Error() + " " + string(out))
		return false
	}
	run := exec.Command("schtasks", "/run", "/TN", "AulaWatchUpdater")
	run.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := run.CombinedOutput(); err != nil {
		logErr("self-update run updater task: " + err.Error() + " " + string(out))
		return false
	}
	logErr(fmt.Sprintf("self-update staged (%s -> %s), triggered AulaWatchUpdater", localSHA[:12], latest.SHA256[:12]))
	return true
}
