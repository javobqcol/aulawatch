//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

var (
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

const (
	mbOK              = 0x00000000
	mbIconInformation = 0x00000040
	mbIconWarning     = 0x00000030
	mbSystemModal     = 0x00001000
	mbTopMost         = 0x00040000
)

func DetectActiveUser() string {
	u := strings.TrimSpace(os.Getenv("USERNAME"))
	if u == "" || strings.EqualFold(u, "SYSTEM") {
		return ""
	}
	return u
}

func ShowMessageBox(title, body string, urgent bool) {
	go func() {
		tPtr, _ := syscall.UTF16PtrFromString(title)
		bPtr, _ := syscall.UTF16PtrFromString(body)
		flags := uintptr(mbOK | mbSystemModal | mbTopMost)
		if urgent {
			flags |= mbIconWarning
		} else {
			flags |= mbIconInformation
		}
		procMessageBoxW.Call(0, uintptr(unsafe.Pointer(bPtr)), uintptr(unsafe.Pointer(tPtr)), flags)
	}()
}

func OpenURL(rawURL string) error {
	low := strings.ToLower(strings.TrimSpace(rawURL))
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return fmt.Errorf("unsupported URL scheme")
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func LogoutUser() error {
	cmd := exec.Command("shutdown", "/l")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func PowerOffHost() error {
	cmd := exec.Command("shutdown", "/s", "/t", "5", "/f")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
