//go:build windows

package overlay

import (
	"sync"
	"syscall"
	"unsafe"

	"bssvisuals/internal/winapi"
)

const className = "BSSVisualsOverlay"

var (
	classOnce sync.Once
	classAtom uintptr

	wndProc = syscall.NewCallback(func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
		r, _, _ := winapi.DefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
		return r
	})
)

func alive(hwnd uintptr) bool {
	if iconic, _, _ := winapi.IsIconic.Call(hwnd); iconic != 0 {
		return false
	}
	if visible, _, _ := winapi.IsWindowVisible.Call(hwnd); visible == 0 {
		return false
	}
	if exists, _, _ := winapi.IsWindow.Call(hwnd); exists == 0 {
		return false
	}
	return true
}

func ensureClass() bool {
	classOnce.Do(func() {
		namePtr, _ := syscall.UTF16PtrFromString(className)
		hInstance, _, _ := winapi.GetModuleHandleW.Call(0)
		wc := winapi.WNDCLASSEXW{
			CbSize:        uint32(unsafe.Sizeof(winapi.WNDCLASSEXW{})),
			LpfnWndProc:   wndProc,
			HInstance:     hInstance,
			LpszClassName: namePtr,
		}
		classAtom, _, _ = winapi.RegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
	return classAtom != 0
}

func pump() {
	var msg winapi.MSG
	for {
		r, _, _ := winapi.PeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, winapi.PM_REMOVE)
		if r == 0 {
			return
		}
		winapi.TranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		winapi.DispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// newSurface создаёт 32-битную DIB-поверхность и выбирает её в новый DC.
func newSurface(refDC uintptr, w, h int32) (dc, bmp, old uintptr, bits unsafe.Pointer) {
	dc, _, _ = winapi.CreateCompatibleDC.Call(refDC)
	if dc == 0 {
		return
	}

	bmi := winapi.BITMAPINFO{}
	bmi.BmiHeader.BiSize = uint32(unsafe.Sizeof(winapi.BITMAPINFOHEADER{}))
	bmi.BmiHeader.BiWidth = w
	bmi.BmiHeader.BiHeight = -h // top-down
	bmi.BmiHeader.BiPlanes = 1
	bmi.BmiHeader.BiBitCount = 32
	bmi.BmiHeader.BiCompression = winapi.BI_RGB

	bmp, _, _ = winapi.CreateDIBSection.Call(
		dc,
		uintptr(unsafe.Pointer(&bmi)),
		uintptr(winapi.DIB_RGB_COLORS),
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bmp == 0 {
		winapi.DeleteDC.Call(dc)
		return
	}

	old, _, _ = winapi.SelectObject.Call(dc, bmp)

	pixels := unsafe.Slice((*uint32)(bits), int(w*h))
	for i := range pixels {
		pixels[i] = 0
	}
	return
}
