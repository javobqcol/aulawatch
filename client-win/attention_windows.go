//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassEx = user32.NewProc("RegisterClassExW")
	procCreateWindowExW = user32.NewProc("CreateWindowExW")
	procDefWindowProcW  = user32.NewProc("DefWindowProcW")
	procDestroyWindow   = user32.NewProc("DestroyWindow")
	procPostQuitMessage = user32.NewProc("PostQuitMessage")
	procGetMessageW     = user32.NewProc("GetMessageW")
	procTranslateMsg    = user32.NewProc("TranslateMessage")
	procDispatchMsgW    = user32.NewProc("DispatchMessageW")
	procPostMessageW    = user32.NewProc("PostMessageW")
	procInvalidateRect  = user32.NewProc("InvalidateRect")
	procBeginPaint      = user32.NewProc("BeginPaint")
	procEndPaint        = user32.NewProc("EndPaint")
	procFillRect        = user32.NewProc("FillRect")
	procDrawTextW       = user32.NewProc("DrawTextW")
	procSetTextColor    = gdi32.NewProc("SetTextColor")
	procSetBkMode       = gdi32.NewProc("SetBkMode")
	procCreateSolidBr   = gdi32.NewProc("CreateSolidBrush")
	procCreateFontW     = gdi32.NewProc("CreateFontW")
)

const (
	wsPopup         = 0x80000000
	wsVisible       = 0x10000000
	wsExTopMost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmClose         = 0x0010
	dtCenter        = 0x00000001
	dtVCenter       = 0x00000004
	dtWordBreak     = 0x00000010
	dtNoPrefix      = 0x00000800
	transparentBk   = 1
	fwBold          = 700
	colorSlateBgRGB = 0x002A170F // BGR for #0f172a
	colorWhiteRGB   = 0x00FFFFFF
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winRect struct {
	left, top, right, bottom int32
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     winRect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type attentionOverlay struct {
	mu      sync.Mutex
	active  bool
	hwnd    uintptr
	title   string
	message string
	regOnce sync.Once
	classOK bool
}

var globalAttention attentionOverlay

func attentionWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		w, _, _ := procGetSystemMetrics.Call(smCxScreen)
		h, _, _ := procGetSystemMetrics.Call(smCyScreen)
		rc := winRect{0, 0, int32(w), int32(h)}
		br, _, _ := procCreateSolidBr.Call(colorSlateBgRGB)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
		procDeleteObject.Call(br)

		procSetBkMode.Call(hdc, transparentBk)
		procSetTextColor.Call(hdc, colorWhiteRGB)

		globalAttention.mu.Lock()
		title := globalAttention.title
		body := globalAttention.message
		globalAttention.mu.Unlock()

		fontName, _ := syscall.UTF16PtrFromString("Segoe UI")
		hFontTitle, _, _ := procCreateFontW.Call(44, 0, 0, 0, fwBold, 0, 0, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(fontName)))
		oldF, _, _ := procSelectObject.Call(hdc, hFontTitle)
		rcTitle := winRect{40, int32(h)/2 - 120, int32(w) - 40, int32(h)/2 - 40}
		tPtr, _ := syscall.UTF16PtrFromString(title)
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(tPtr)), uintptr(^uint(0)), uintptr(unsafe.Pointer(&rcTitle)), dtCenter|dtVCenter|dtNoPrefix)
		procSelectObject.Call(hdc, oldF)
		procDeleteObject.Call(hFontTitle)

		hFontBody, _, _ := procCreateFontW.Call(28, 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(fontName)))
		oldF2, _, _ := procSelectObject.Call(hdc, hFontBody)
		rcBody := winRect{80, int32(h)/2 - 20, int32(w) - 80, int32(h)/2 + 180}
		bPtr, _ := syscall.UTF16PtrFromString(body)
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(bPtr)), uintptr(^uint(0)), uintptr(unsafe.Pointer(&rcBody)), dtCenter|dtWordBreak|dtNoPrefix)
		procSelectObject.Call(hdc, oldF2)
		procDeleteObject.Call(hFontBody)

		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func SyncAttentionOverlay(active bool, title, message string) {
	cleanMsg := strings.TrimSpace(message)
	if cleanMsg == "" {
		cleanMsg = title
	}
	globalAttention.mu.Lock()
	globalAttention.title = title
	globalAttention.message = cleanMsg
	if !active {
		hwnd := globalAttention.hwnd
		globalAttention.active = false
		globalAttention.hwnd = 0
		globalAttention.mu.Unlock()
		if hwnd != 0 {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		return
	}
	if globalAttention.active && globalAttention.hwnd != 0 {
		hwnd := globalAttention.hwnd
		globalAttention.mu.Unlock()
		procInvalidateRect.Call(hwnd, 0, 1)
		return
	}
	globalAttention.active = true
	globalAttention.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandle.Call(0)
		clsName, _ := syscall.UTF16PtrFromString("AulaWatchAttentionWnd")
		globalAttention.regOnce.Do(func() {
			wc := wndClassExW{
				cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				lpfnWndProc:   syscall.NewCallback(attentionWndProc),
				hInstance:     hInst,
				lpszClassName: clsName,
			}
			atom, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
			globalAttention.classOK = atom != 0
		})
		if !globalAttention.classOK {
			globalAttention.mu.Lock()
			globalAttention.active = false
			globalAttention.mu.Unlock()
			return
		}

		w, _, _ := procGetSystemMetrics.Call(smCxScreen)
		h, _, _ := procGetSystemMetrics.Call(smCyScreen)
		wndTitle, _ := syscall.UTF16PtrFromString(title)
		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopMost|wsExToolWindow,
			uintptr(unsafe.Pointer(clsName)),
			uintptr(unsafe.Pointer(wndTitle)),
			wsPopup|wsVisible,
			0, 0, w, h,
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			globalAttention.mu.Lock()
			globalAttention.active = false
			globalAttention.mu.Unlock()
			return
		}

		globalAttention.mu.Lock()
		stillActive := globalAttention.active
		globalAttention.hwnd = hwnd
		globalAttention.mu.Unlock()
		if !stillActive {
			procDestroyWindow.Call(hwnd)
			return
		}

		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMsgW.Call(uintptr(unsafe.Pointer(&m)))
		}
		globalAttention.mu.Lock()
		if globalAttention.hwnd == hwnd {
			globalAttention.hwnd = 0
			globalAttention.active = false
		}
		globalAttention.mu.Unlock()
	}()
}
