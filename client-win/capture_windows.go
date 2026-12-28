//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	gdi32                = syscall.NewLazyDLL("gdi32.dll")
	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procCreateCompatDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatBmp  = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procBitBlt           = gdi32.NewProc("BitBlt")
	procGetDIBits        = gdi32.NewProc("GetDIBits")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procDeleteDC         = gdi32.NewProc("DeleteDC")
)

const (
	smCxScreen = 0
	smCyScreen = 1
	srccopy    = 0x00CC0020
	biRGB      = 0
	dibRGBCols = 0
)

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type bitmapInfo struct {
	bmiHeader bitmapInfoHeader
	bmiColors [1]uint32
}

// CaptureScreenJPEG captures the primary Windows desktop via pure Win32 GDI
// and returns a compact JPEG (800px q68 grid / 1280px q80 focus).
func CaptureScreenJPEG(focus bool) ([]byte, error) {
	w, _, _ := procGetSystemMetrics.Call(smCxScreen)
	h, _, _ := procGetSystemMetrics.Call(smCyScreen)
	srcW, srcH := int(w), int(h)
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("invalid screen size: %dx%d", srcW, srcH)
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hBmp, _, _ := procCreateCompatBmp.Call(hdcScreen, uintptr(srcW), uintptr(srcH))
	if hBmp == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBmp)
	ok, _, _ := procBitBlt.Call(hdcMem, 0, 0, uintptr(srcW), uintptr(srcH), hdcScreen, 0, 0, srccopy)
	// Microsoft GDI requirement: hBmp MUST be deselected from hdcMem before calling GetDIBits.
	procSelectObject.Call(hdcMem, oldObj)
	if ok == 0 {
		return nil, fmt.Errorf("BitBlt failed")
	}

	var bi bitmapInfo
	bi.bmiHeader.biSize = uint32(unsafe.Sizeof(bi.bmiHeader))
	bi.bmiHeader.biWidth = int32(srcW)
	bi.bmiHeader.biHeight = -int32(srcH) // top-down
	bi.bmiHeader.biPlanes = 1
	bi.bmiHeader.biBitCount = 32
	bi.bmiHeader.biCompression = biRGB

	buf := make([]byte, srcW*srcH*4)
	rows, _, _ := procGetDIBits.Call(
		hdcMem,
		hBmp,
		0,
		uintptr(srcH),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBCols,
	)
	if rows == 0 {
		return nil, fmt.Errorf("GetDIBits failed")
	}

	maxW, quality := 800, 68
	if focus {
		maxW, quality = 1280, 80
	}
	img := bgraToResizedRGBA(buf, srcW, srcH, maxW)
	return encodeJPEG(img, quality)
}
