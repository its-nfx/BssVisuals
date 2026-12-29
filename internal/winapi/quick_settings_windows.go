//go:build windows

package winapi

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	shellCOM        = syscall.NewLazyDLL("ole32.dll")
	initializeCOM   = shellCOM.NewProc("CoInitializeEx")
	createCOM       = shellCOM.NewProc("CoCreateInstance")
	uninitializeCOM = shellCOM.NewProc("CoUninitialize")
)

// QuickSettings меняет только наше окно. Асинхронная смена порядка окон
// не требует ожидания потока Gio и не активирует окно при снятии закрепления.
func QuickSettings(hwnd uintptr, enabled bool) bool {
	const (
		notTopmost     = ^uintptr(1)
		noMove         = 0x0002
		asyncWindowPos = 0x4000
	)
	order := notTopmost
	if enabled {
		order = HWND_TOPMOST
	}
	SetWindowPos.Call(hwnd, order, 0, 0, 0, 0, noMove|SWP_NOSIZE|SWP_NOACTIVATE|asyncWindowPos)
	return markFullscreen(hwnd, enabled)
}

// ITaskbarList2 сообщает оболочке, что панель задач должна уступить место
// активному окну. Не скрываем Explorer и не меняем настройки рабочего стола.
func markFullscreen(hwnd uintptr, enabled bool) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const apartmentThreaded = 2
	hr, _, _ := initializeCOM.Call(0, apartmentThreaded)
	if int32(hr) < 0 {
		return false
	}
	defer uninitializeCOM.Call()

	class := syscall.GUID{Data1: 0x56fdf344, Data2: 0xfd6d, Data3: 0x11d0, Data4: [8]byte{0x95, 0x8a, 0, 0x60, 0x97, 0xc9, 0xa0, 0x90}}
	iid := syscall.GUID{Data1: 0x602d4995, Data2: 0xb13a, Data3: 0x429b, Data4: [8]byte{0xa6, 0x6e, 0x19, 0x35, 0xe4, 0x4f, 0x43, 0x17}}
	type taskbarMethods struct {
		queryInterface, addRef, release                    uintptr
		init, addTab, deleteTab, activateTab, setActiveAlt uintptr
		markFullscreenWindow                               uintptr
	}
	var bar *struct{ methods *taskbarMethods }
	const inProcServer = 1
	hr, _, _ = createCOM.Call(uintptr(unsafe.Pointer(&class)), 0, inProcServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&bar)))
	if int32(hr) < 0 || bar == nil {
		return false
	}
	this := uintptr(unsafe.Pointer(bar))
	defer syscall.SyscallN(bar.methods.release, this)
	hr, _, _ = syscall.SyscallN(bar.methods.init, this)
	if int32(hr) < 0 {
		return false
	}
	var flag uintptr
	if enabled {
		flag = 1
	}
	hr, _, _ = syscall.SyscallN(bar.methods.markFullscreenWindow, this, hwnd, flag)
	return int32(hr) >= 0
}
