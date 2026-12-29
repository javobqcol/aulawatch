//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"unicode/utf16"
	"unsafe"
)

var (
	procSendInput = user32.NewProc("SendInput")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove        = 0x0001
	mouseEventLeftDown    = 0x0002
	mouseEventLeftUp      = 0x0004
	mouseEventRightDown   = 0x0008
	mouseEventRightUp     = 0x0010
	mouseEventMiddleDown  = 0x0020
	mouseEventMiddleUp    = 0x0040
	mouseEventWheel       = 0x0800
	mouseEventVirtualDesk = 0x4000
	mouseEventAbsolute    = 0x8000

	keyEventKeyUp   = 0x0002
	keyEventUnicode = 0x0004
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// On 64-bit Windows, INPUT is 40 bytes (4-byte type + 4-byte pad + 32-byte union).
type winInput struct {
	inputType uint32
	_pad      uint32
	data      [32]byte
}

func sendWinMouse(dx, dy int32, mouseData uint32, flags uint32) {
	var in winInput
	in.inputType = inputMouse
	mi := mouseInput{dx: dx, dy: dy, mouseData: mouseData, dwFlags: flags}
	*(*mouseInput)(unsafe.Pointer(&in.data[0])) = mi
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendWinKey(vk, scan uint16, flags uint32) {
	var in winInput
	in.inputType = inputKeyboard
	ki := keybdInput{wVk: vk, wScan: scan, dwFlags: flags}
	*(*keybdInput)(unsafe.Pointer(&in.data[0])) = ki
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func normCoord(v float64) int32 {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	return int32(v * 65535.0)
}

// InjectInput replays a teacher browser mouse/keyboard event inside the active Windows session.
func InjectInput(ev InputEvent) {
	switch ev.Type {
	case "move":
		sendWinMouse(normCoord(ev.X), normCoord(ev.Y), 0, mouseEventMove|mouseEventAbsolute|mouseEventVirtualDesk)
	case "down":
		var flag uint32 = mouseEventLeftDown
		if ev.Btn == 1 {
			flag = mouseEventMiddleDown
		} else if ev.Btn == 2 {
			flag = mouseEventRightDown
		}
		sendWinMouse(normCoord(ev.X), normCoord(ev.Y), 0, mouseEventMove|mouseEventAbsolute|mouseEventVirtualDesk|flag)
	case "up":
		var flag uint32 = mouseEventLeftUp
		if ev.Btn == 1 {
			flag = mouseEventMiddleUp
		} else if ev.Btn == 2 {
			flag = mouseEventRightUp
		}
		sendWinMouse(normCoord(ev.X), normCoord(ev.Y), 0, mouseEventMove|mouseEventAbsolute|mouseEventVirtualDesk|flag)
	case "wheel":
		if ev.D != 0 {
			sendWinMouse(0, 0, uint32(int32(ev.D)), mouseEventWheel)
		}
	case "key":
		// Use KEYEVENTF_UNICODE for printable single characters (handles Spanish accents/ñ cleanly).
		if ev.Char != "" && len([]rune(ev.Char)) == 1 && ev.VK == 0 {
			r := []rune(ev.Char)[0]
			for _, u16 := range utf16.Encode([]rune{r}) {
				flags := uint32(keyEventUnicode)
				if !ev.Down {
					flags |= keyEventKeyUp
				}
				sendWinKey(0, u16, flags)
			}
			return
		}
		if ev.VK != 0 {
			flags := uint32(0)
			if !ev.Down {
				flags |= keyEventKeyUp
			}
			sendWinKey(ev.VK, 0, flags)
		}
	}
}
