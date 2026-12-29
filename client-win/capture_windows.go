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
	procCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	procGdiFlush         = gdi32.NewProc("GdiFlush")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procBitBlt           = gdi32.NewProc("BitBlt")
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

	var bi bitmapInfo
	bi.bmiHeader.biSize = uint32(unsafe.Sizeof(bi.bmiHeader))
	bi.bmiHeader.biWidth = int32(srcW)
	bi.bmiHeader.biHeight = -int32(srcH) // top-down
	bi.bmiHeader.biPlanes = 1
	bi.bmiHeader.biBitCount = 32
	bi.bmiHeader.biCompression = biRGB
	bi.bmiHeader.biSizeImage = uint32(srcW * srcH * 4)

	var ppvBits unsafe.Pointer
	hBmp, _, errDIB := procCreateDIBSection.Call(
		hdcScreen,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBCols,
		uintptr(unsafe.Pointer(&ppvBits)),
		0,
		0,
	)
	if hBmp == 0 || ppvBits == nil {
		return nil, fmt.Errorf("CreateDIBSection failed (%dx%d): %v", srcW, srcH, errDIB)
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBmp)
	ok, _, errBlt := procBitBlt.Call(hdcMem, 0, 0, uintptr(srcW), uintptr(srcH), hdcScreen, 0, 0, srccopy)
	procGdiFlush.Call()
	procSelectObject.Call(hdcMem, oldObj)
	if ok == 0 {
		return nil, fmt.Errorf("BitBlt failed (%dx%d): %v", srcW, srcH, errBlt)
	}

	raw := unsafe.Slice((*byte)(ppvBits), srcW*srcH*4)
	buf := make([]byte, len(raw))
	copy(buf, raw)

	maxW, quality := 800, 68
	if focus {
		maxW, quality = 1280, 80
	}
	img := bgraToResizedRGBA(buf, srcW, srcH, maxW)
	return encodeJPEG(img, quality)
}
