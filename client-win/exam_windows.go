//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func regAdd(key, valName, regType, data string) {
	_ = runHidden("reg", "add", key, "/v", valName, "/t", regType, "/d", data, "/f")
}

func regDelete(key, valName string) {
	_ = runHidden("reg", "delete", key, "/v", valName, "/f")
}

func regDeleteKey(key string) {
	_ = runHidden("reg", "delete", key, "/f")
}

// ApplyExamPolicies enforces or cleanly reverts browser Exam Mode policies (Chrome/Edge HKCU)
// and USB storage blocking (HKLM USBSTOR, best-effort when elevated).
func ApplyExamPolicies(examActive bool, allowlist []string) {
	chromeKey := `HKCU\Software\Policies\Google\Chrome`
	edgeKey := `HKCU\Software\Policies\Microsoft\Edge`
	usbKey := `HKLM\SYSTEM\CurrentControlSet\Services\USBSTOR`

	if !examActive {
		regDelete(chromeKey, "IncognitoModeAvailability")
		regDelete(chromeKey, "DeveloperToolsAvailability")
		regDeleteKey(chromeKey + `\URLBlocklist`)
		regDeleteKey(chromeKey + `\URLAllowlist`)

		regDelete(edgeKey, "InPrivateModeAvailability")
		regDelete(edgeKey, "DeveloperToolsAvailability")
		regDeleteKey(edgeKey + `\URLBlocklist`)
		regDeleteKey(edgeKey + `\URLAllowlist`)

		regAdd(usbKey, "Start", "REG_DWORD", "3")
		return
	}

	// Disable incognito/InPrivate & DevTools
	regAdd(chromeKey, "IncognitoModeAvailability", "REG_DWORD", "1")
	regAdd(chromeKey, "DeveloperToolsAvailability", "REG_DWORD", "2")
	regAdd(edgeKey, "InPrivateModeAvailability", "REG_DWORD", "1")
	regAdd(edgeKey, "DeveloperToolsAvailability", "REG_DWORD", "2")

	// Block all URLs except allowlist
	regDeleteKey(chromeKey + `\URLBlocklist`)
	regDeleteKey(chromeKey + `\URLAllowlist`)
	regDeleteKey(edgeKey + `\URLBlocklist`)
	regDeleteKey(edgeKey + `\URLAllowlist`)
	regAdd(chromeKey+`\URLBlocklist`, "1", "REG_SZ", "*")
	regAdd(edgeKey+`\URLBlocklist`, "1", "REG_SZ", "*")

	idx := 1
	for _, raw := range allowlist {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		k := fmt.Sprintf("%d", idx)
		regAdd(chromeKey+`\URLAllowlist`, k, "REG_SZ", u)
		regAdd(edgeKey+`\URLAllowlist`, k, "REG_SZ", u)
		idx++
	}

	// Block USB mass storage (requires admin/SYSTEM privilege; ignored silently if limited)
	regAdd(usbKey, "Start", "REG_DWORD", "4")
}

// CloseBrowsersForExam closes open browsers gracefully once when transitioning into exam mode.
func CloseBrowsersForExam(title, body string) {
	ShowMessageBox(title, body, true)
	go func() {
		for _, procName := range []string{"chrome.exe", "msedge.exe", "firefox.exe", "brave.exe"} {
			_ = runHidden("taskkill", "/IM", procName)
		}
	}()
}

// SyncRemoteRDP prepares or cleans up an ephemeral local RDP account (language-independent SID S-1-5-32-555)
// and enables Windows Terminal Services (best-effort when running elevated).
func SyncRemoteRDP(active bool, username, password string) {
	if username == "" {
		username = "labwatch"
	}
	if !active {
		_ = runHidden("net", "user", username, "/delete")
		return
	}
	// Enable RDP on :3389 (best-effort; requires admin/SYSTEM)
	regAdd(`HKLM\System\CurrentControlSet\Control\Terminal Server`, "fDenyTSConnections", "REG_DWORD", "0")
	_ = runHidden("netsh", "advfirewall", "firewall", "set", "rule", "group=remote desktop", "new", "enable=Yes")
	if password != "" {
		_ = runHidden("net", "user", username, password, "/add", "/yes")
		_ = runHidden("net", "user", username, password)
		// Add to Remote Desktop Users via language-independent SID/name fallback
		_ = runHidden("powershell", "-NoProfile", "-Command",
			fmt.Sprintf(`try { Add-LocalGroupMember -SID "S-1-5-32-555" -Member "%s" -ErrorAction SilentlyContinue } catch {}`, username))
	}
}
