//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

// CheckAndApplySelfUpdate is a no-op stub on non-Windows builds.
func CheckAndApplySelfUpdate(api *APIClient, taskName string) bool { return false }
