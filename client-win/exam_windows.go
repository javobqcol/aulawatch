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

// ApplyExamPolicies enforces or cleanly reverts browser Exam Mode policies (Chrome/Edge HKLM+HKCU)
// and USB storage blocking (HKLM USBSTOR, best-effort when elevated).
func ApplyExamPolicies(examActive bool, allowlist []string) {
	chromeKeys := []string{
		`HKLM\SOFTWARE\Policies\Google\Chrome`,
		`HKCU\Software\Policies\Google\Chrome`,
	}
	edgeKeys := []string{
		`HKLM\SOFTWARE\Policies\Microsoft\Edge`,
		`HKCU\Software\Policies\Microsoft\Edge`,
	}
	usbKey := `HKLM\SYSTEM\CurrentControlSet\Services\USBSTOR`

	if !examActive {
		for _, k := range chromeKeys {
			regDelete(k, "IncognitoModeAvailability")
			regDelete(k, "DeveloperToolsAvailability")
			regDeleteKey(k + `\URLBlocklist`)
			regDeleteKey(k + `\URLAllowlist`)
		}
		for _, k := range edgeKeys {
			regDelete(k, "InPrivateModeAvailability")
			regDelete(k, "DeveloperToolsAvailability")
			regDeleteKey(k + `\URLBlocklist`)
			regDeleteKey(k + `\URLAllowlist`)
		}
		regAdd(usbKey, "Start", "REG_DWORD", "3")
		setUSBDisksOffline(false)
		return
	}

	for _, k := range chromeKeys {
		regAdd(k, "IncognitoModeAvailability", "REG_DWORD", "1")
		regAdd(k, "DeveloperToolsAvailability", "REG_DWORD", "2")
		regDeleteKey(k + `\URLBlocklist`)
		regDeleteKey(k + `\URLAllowlist`)
		regAdd(k+`\URLBlocklist`, "1", "REG_SZ", "*")
	}
	for _, k := range edgeKeys {
		regAdd(k, "InPrivateModeAvailability", "REG_DWORD", "1")
		regAdd(k, "DeveloperToolsAvailability", "REG_DWORD", "2")
		regDeleteKey(k + `\URLBlocklist`)
		regDeleteKey(k + `\URLAllowlist`)
		regAdd(k+`\URLBlocklist`, "1", "REG_SZ", "*")
	}

	idx := 1
	for _, raw := range allowlist {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		v := fmt.Sprintf("%d", idx)
		for _, k := range chromeKeys {
			regAdd(k+`\URLAllowlist`, v, "REG_SZ", u)
		}
		for _, k := range edgeKeys {
			regAdd(k+`\URLAllowlist`, v, "REG_SZ", u)
		}
		idx++
	}

	// Block USB mass storage (requires admin/SYSTEM privilege; ignored silently if limited)
	regAdd(usbKey, "Start", "REG_DWORD", "4")
	setUSBDisksOffline(true)
}

func setUSBDisksOffline(offline bool) {
	val := "$false"
	if offline {
		val = "$true"
	}
	script := fmt.Sprintf(
		"Get-Disk -ErrorAction SilentlyContinue | Where-Object { $_.BusType -eq 'USB' -and -not $_.IsBoot -and -not $_.IsSystem } | Set-Disk -IsOffline %s -ErrorAction SilentlyContinue",
		val,
	)
	_ = runHidden("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
}

// CloseBrowsersForExam closes open browsers once when transitioning into exam mode.
// Uses /F so Edge Startup Boost and background Chrome processes actually reload policies.
func CloseBrowsersForExam(title, body string) {
	ShowMessageBox(title, body, true)
	go func() {
		for _, procName := range []string{"chrome.exe", "msedge.exe", "firefox.exe", "brave.exe"} {
			_ = runHidden("taskkill", "/F", "/IM", procName)
		}
	}()
}

// SyncRemoteRDP prepares or cleans up an ephemeral local RDP account (language-independent SID S-1-5-32-555),
// enables Windows Terminal Services, and opens TCP 3389 with a language-independent firewall rule.
func SyncRemoteRDP(active bool, username, password string) {
	if username == "" {
		username = "aulawatch"
	}
	if !active {
		_ = runHidden("net", "user", username, "/delete")
		_ = runHidden("netsh", "advfirewall", "firewall", "delete", "rule", "name=AulaWatch RDP")
		return
	}
	// Enable RDP on :3389 and ensure TermService is running (requires admin/SYSTEM)
	regAdd(`HKLM\System\CurrentControlSet\Control\Terminal Server`, "fDenyTSConnections", "REG_DWORD", "0")
	regAdd(`HKLM\System\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp`, "UserAuthentication", "REG_DWORD", "1")
	_ = runHidden("sc", "config", "TermService", "start=", "auto")
	_ = runHidden("sc", "start", "TermService")
	// Language-independent firewall rule (works on EN/ES/any Windows locale)
	_ = runHidden("netsh", "advfirewall", "firewall", "delete", "rule", "name=AulaWatch RDP")
	_ = runHidden("netsh", "advfirewall", "firewall", "add", "rule", "name=AulaWatch RDP", "dir=in", "action=allow", "protocol=TCP", "localport=3389")
	if password != "" {
		_ = runHidden("net", "user", username, password, "/add", "/yes")
		_ = runHidden("net", "user", username, password)
		// Add to Remote Desktop Users via language-independent Well-Known SID
		_ = runHidden("powershell", "-NoProfile", "-Command",
			fmt.Sprintf(`try { Add-LocalGroupMember -SID "S-1-5-32-555" -Member "%s" -ErrorAction SilentlyContinue } catch {}`, username))
	}
}
