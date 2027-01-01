//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
)

var (
	demoMu     sync.Mutex
	demoStream string
	demoCmd    *exec.Cmd
)

func findDemoBrowser() (path string, isEdge bool) {
	candidates := []struct {
		p    string
		edge bool
	}{
		{filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"), true},
		{filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"), true},
		{filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"), false},
		{filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"), false},
	}
	for _, c := range candidates {
		if st, err := os.Stat(c.p); err == nil && !st.IsDir() {
			return c.p, c.edge
		}
	}
	if p, err := exec.LookPath("msedge.exe"); err == nil {
		return p, true
	}
	if p, err := exec.LookPath("chrome.exe"); err == nil {
		return p, false
	}
	return "", false
}

func stopDemoLocked() {
	if demoCmd != nil && demoCmd.Process != nil {
		pid := demoCmd.Process.Pid
		c := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = c.Run()
	}
	demoCmd = nil
	demoStream = ""
}

// SyncDemoViewer launches or closes a dedicated fullscreen Edge/Chrome kiosk window
// playing the teacher's WebRTC WHEP broadcast without touching the student's own browser.
func SyncDemoViewer(cfg Config, d *DemoDirective) {
	demoMu.Lock()
	defer demoMu.Unlock()

	if d == nil || !d.Active || d.Stream == "" || d.ViewToken == "" {
		if demoStream != "" || demoCmd != nil {
			stopDemoLocked()
		}
		return
	}
	if demoStream == d.Stream && demoCmd != nil && demoCmd.Process != nil {
		return
	}
	stopDemoLocked()

	viewerURL := buildDemoViewerURL(cfg.ServerURL, d)
	if viewerURL == "" {
		return
	}
	bin, isEdge := findDemoBrowser()
	if bin == "" {
		logErr("demo viewer: neither msedge.exe nor chrome.exe found")
		return
	}

	profileDir := filepath.Join(os.TempDir(), "aulawatch-demo-profile")
	_ = os.MkdirAll(profileDir, 0o700)
	args := []string{
		"--kiosk", viewerURL,
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-session-crashed-bubble",
		"--autoplay-policy=no-user-gesture-required",
	}
	if isEdge {
		args = append(args, "--edge-kiosk-type=fullscreen")
	}
	if cfg.InsecureSkipVerify {
		args = append(args, "--ignore-certificate-errors")
	}
	cmd := exec.Command(bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		logErr("demo viewer start: " + err.Error())
		return
	}
	demoStream = d.Stream
	demoCmd = cmd
}
