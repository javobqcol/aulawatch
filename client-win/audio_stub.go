//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

func SetSystemSpeakerMute(mute bool) error {
	_ = mute
	return nil
}
