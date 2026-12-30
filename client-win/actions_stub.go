//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"strings"
)

func DetectActiveUser() string          { return "" }
func ShowMessageBox(title, body string, urgent bool) {}
func LogoutUser() error                 { return nil }
func PowerOffHost() error               { return nil }

func OpenURL(rawURL string) error {
	low := strings.ToLower(strings.TrimSpace(rawURL))
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return fmt.Errorf("unsupported URL scheme")
	}
	return nil
}
