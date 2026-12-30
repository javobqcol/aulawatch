//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "fmt"

func CaptureScreenJPEG(focus bool) ([]byte, error) {
	return nil, fmt.Errorf("screen capture is only supported on Windows")
}
