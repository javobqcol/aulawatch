//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

// SyncDemoViewer is a no-op stub on non-Windows builds.
func SyncDemoViewer(cfg Config, d *DemoDirective) {}
