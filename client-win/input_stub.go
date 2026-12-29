//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

// InjectInput is a no-op stub on non-Windows builds.
func InjectInput(ev InputEvent) {}
