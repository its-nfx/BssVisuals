//go:build windows

package winapi

import (
	"runtime"
	"unsafe"
)

var (
	isWindowEnabled   = user32.NewProc("IsWindowEnabled")
	attachThreadInput = user32.NewProc("AttachThreadInput")
	isHungAppWindow   = user32.NewProc("IsHungAppWindow")
	ShowWindowAsync   = user32.NewProc("ShowWindowAsync")
	flashWindowEx     = user32.NewProc("FlashWindowEx")
	getWindowRect     = user32.NewProc("GetWindowRect")
	monitorFromWindow = user32.NewProc("MonitorFromWindow")
	getMonitorInfo    = user32.NewProc("GetMonitorInfoW")
)

func RightCtrlHeld() bool {
	const vkRControl = 0xA3
	state, _, _ := asyncKey.Call(vkRControl)
	return state&0x8000 != 0
}

func ForegroundRoot() uintptr {
	fg, _, _ := GetForegroundWindow.Call()
	root, _, _ := GetAncestor.Call(fg, GA_ROOT)
	return root
}

// SwitchFocus не меняет режим полноэкранного окна и не перехватывает
// фокус, если пользователь успел переключиться в другую программу.
func SwitchFocus(from, to uintptr) bool {
	if from == 0 || to == 0 || ForegroundRoot() != from {
		return false
	}
	if enabled, _, _ := isWindowEnabled.Call(to); enabled == 0 {
		return false
	}
	if minimized, _, _ := IsIconic.Call(to); minimized != 0 {
		ShowWindowAsync.Call(to, SW_RESTORE)
	}
	if ok, _, _ := SetForegroundWindow.Call(to); ok != 0 {
		return true
	}
	if ForegroundRoot() == from && retryFocus(from, to) {
		return true
	}
	return ForegroundRoot() == to
}

// Когда Windows отказала фоновому окну, на время одного вызова объединяем
// очереди ввода вызывающего потока и активного окна. Ввод не генерируем.
func retryFocus(from, to uintptr) bool {
	if hung, _, _ := isHungAppWindow.Call(from); hung != 0 {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var msg MSG
	PeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	self, _, _ := GetCurrentThreadId.Call()
	other, _, _ := GetWindowThreadProcessId.Call(from, 0)
	if other == 0 || other == self || ForegroundRoot() != from {
		return false
	}
	if ok, _, _ := attachThreadInput.Call(self, other, 1); ok == 0 {
		return false
	}
	defer attachThreadInput.Call(self, other, 0)
	ok, _, _ := SetForegroundWindow.Call(to)
	return ok != 0
}

func MinimizeInactive(hwnd uintptr) {
	const swShowMinNoActive = 7
	ShowWindowAsync.Call(hwnd, swShowMinNoActive)
}

const (
	flashStop       = 0
	flashTray       = 0x00000002
	flashUntilFocus = 0x0000000C
)

type flashWindowInfo struct {
	size    uint32
	hwnd    uintptr
	flags   uint32
	count   uint32
	timeout uint32
}

func FlashTaskbar(hwnd uintptr, enabled bool) {
	flags := uint32(flashStop)
	if enabled {
		flags = flashTray | flashUntilFocus
	}
	info := flashWindowInfo{hwnd: hwnd, flags: flags}
	info.size = uint32(unsafe.Sizeof(info))
	flashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}

type monitorInfo struct {
	size          uint32
	monitor, work RECT
	flags         uint32
}

// PlaceWindowPair располагает два окна рядом в рабочей области монитора,
// если они помещаются при текущем масштабе.
func PlaceWindowPair(first, second uintptr) {
	const monitorDefaultToNearest = 2
	const asyncWindowPos = 0x4000
	monitor, _, _ := monitorFromWindow.Call(first, monitorDefaultToNearest)
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	var a, b RECT
	if ok, _, _ := getWindowRect.Call(first, uintptr(unsafe.Pointer(&a))); ok == 0 {
		return
	}
	if ok, _, _ := getWindowRect.Call(second, uintptr(unsafe.Pointer(&b))); ok == 0 {
		return
	}
	const gap int32 = 12
	aw, ah, bw, bh := a.Right-a.Left, a.Bottom-a.Top, b.Right-b.Left, b.Bottom-b.Top
	width, height := info.work.Right-info.work.Left, info.work.Bottom-info.work.Top
	if aw+bw+gap > width || max(ah, bh) > height {
		return
	}
	x := info.work.Left + (width-aw-bw-gap)/2
	y := info.work.Top + (height-ah)/2
	flags := uintptr(SWP_NOSIZE | SWP_NOZORDER | SWP_NOACTIVATE | asyncWindowPos)
	SetWindowPos.Call(first, 0, uintptr(x), uintptr(y), 0, 0, flags)
	SetWindowPos.Call(second, 0, uintptr(x+aw+gap), uintptr(info.work.Top+(height-bh)/2), 0, 0, flags)
}
