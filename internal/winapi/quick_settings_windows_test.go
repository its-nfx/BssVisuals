//go:build windows

package winapi

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestQuickSettingsHiddenWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := CreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, WS_POPUP, 0, 0, 300, 200, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Skip("no desktop:", err)
	}
	defer DestroyWindow.Call(hwnd)
	for _, enabled := range []bool{true, false} {
		accepted := QuickSettings(hwnd, enabled)
		style, _, _ := GetWindowLong.Call(hwnd, GWL_EXSTYLE)
		if (style&WS_EX_TOPMOST != 0) != enabled {
			t.Fatal("unexpected topmost flag", style)
		}
		t.Logf("topmost=%t, shell accepted fullscreen request=%t", enabled, accepted)
	}
}
