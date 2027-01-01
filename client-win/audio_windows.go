//go:build windows

// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidMMDeviceEnumerator = comGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = comGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioEndpointVolume = comGUID{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

const (
	coinitMultithreaded = 0x0
	clsctxAll           = 23
	eRender             = 0
	eConsole            = 0
)

func comVtbl(obj uintptr, index uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtbl + index*unsafe.Sizeof(uintptr(0))))
}

func comRelease(obj uintptr) {
	if obj != 0 {
		syscall.SyscallN(comVtbl(obj, 2), obj)
	}
}

// SetSystemSpeakerMute sets the Windows default render audio endpoint mute state via
// CoreAudio/WASAPI IAudioEndpointVolume::SetMute (zero external dependencies).
func SetSystemSpeakerMute(mute bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}

	var enumerator uintptr
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if int32(hr) < 0 || enumerator == 0 {
		return fmt.Errorf("CoCreateInstance(MMDeviceEnumerator): 0x%x", uint32(hr))
	}
	defer comRelease(enumerator)

	var device uintptr
	// IMMDeviceEnumerator::GetDefaultAudioEndpoint (vtbl index 4)
	hr, _, _ = syscall.SyscallN(
		comVtbl(enumerator, 4),
		enumerator,
		eRender,
		eConsole,
		uintptr(unsafe.Pointer(&device)),
	)
	if int32(hr) < 0 || device == 0 {
		return fmt.Errorf("GetDefaultAudioEndpoint: 0x%x", uint32(hr))
	}
	defer comRelease(device)

	var endpointVol uintptr
	// IMMDevice::Activate (vtbl index 3)
	hr, _, _ = syscall.SyscallN(
		comVtbl(device, 3),
		device,
		uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)),
		clsctxAll,
		0,
		uintptr(unsafe.Pointer(&endpointVol)),
	)
	if int32(hr) < 0 || endpointVol == 0 {
		return fmt.Errorf("IMMDevice::Activate(IAudioEndpointVolume): 0x%x", uint32(hr))
	}
	defer comRelease(endpointVol)

	var bMute uintptr
	if mute {
		bMute = 1
	}
	// IAudioEndpointVolume::SetMute (vtbl index 14)
	hr, _, _ = syscall.SyscallN(
		comVtbl(endpointVol, 14),
		endpointVol,
		bMute,
		0,
	)
	if int32(hr) < 0 {
		return fmt.Errorf("IAudioEndpointVolume::SetMute: 0x%x", uint32(hr))
	}
	return nil
}
