//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

func ApplyExamPolicies(examActive bool, allowlist []string) {}
func CloseBrowsersForExam(title, body string)               {}
func SyncRemoteRDP(active bool, username, password string)  {}
