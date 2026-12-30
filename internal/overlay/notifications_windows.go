//go:build windows

package overlay

import (
	"bssflow/internal/appearance"
	"bssflow/internal/roblox"
	"bssflow/internal/winapi"
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"syscall"
	"time"
	"unsafe"
)

func monitoredPanel(state appearance.Watermark) appearance.BuffPanelSettings {
	p, n := state.BuffPanel, state.Notifications
	if !n.Enabled {
		return p
	}
	if !p.Enabled {
		p = appearance.BuffPanelSettings{Enabled: true}
	}
	p.RedBoost = p.RedBoost || n.RedBoost
	p.Focus = p.Focus || n.Focus
	p.Precision = p.Precision || n.Precision
	p.ScorchingStar = p.ScorchingStar || n.ScorchingStar
	return p
}

type notificationLayer struct {
	window         uintptr
	until          []time.Time
	fired          [4]bool
	seen           [4]time.Time
	cards          []appearance.Notice
	position       winapi.POINT
	scale, opacity int
}

func (l *notificationLayer) hide() {
	if l.window != 0 && len(l.cards) > 0 {
		winapi.ShowWindow.Call(l.window, winapi.SW_HIDE)
	}
	l.cards = nil
	l.until = nil
}
func (l *notificationLayer) reset() {
	l.hide()
	l.fired = [4]bool{}
}
func (l *notificationLayer) close() {
	if l.window != 0 {
		winapi.DestroyWindow.Call(l.window)
	}
}

func (l *notificationLayer) events(n appearance.Notifications, timers [maxBuffRows]int, left int, now time.Time) []appearance.Notice {
	var result []appearance.Notice
	for i, on := range []bool{n.RedBoost, n.Focus, n.Precision, n.ScorchingStar} {
		value, limit, index := timers[i], n.Seconds, i
		if i == 3 {
			value, limit, index = left, n.Tokens, scorchingIndex
		}
		// Короткое выпадение детектора не должно повторять сигнал.
		if !on || value > limit || (value == 0 && now.Sub(l.seen[i]) > 2*time.Second) {
			l.fired[i] = false
		}
		if !on || value <= 0 {
			continue
		}
		l.seen[i] = now
		if value > limit || l.fired[i] {
			continue
		}
		l.fired[i] = true
		detail := fmt.Sprintf("Expires in %ds", value)
		if i == 3 {
			detail = fmt.Sprintf("%d tokens left", value)
			if value == 1 {
				detail = "1 token left"
			}
		}
		result = append(result, appearance.Notice{Title: buffNames[index], Detail: detail})
	}
	return result
}

func (l *notificationLayer) update(screen uintptr, r roblox.Rect, n appearance.Notifications, timers [maxBuffRows]int, left int, now time.Time) {
	expired := false
	for len(l.until) > 0 && !now.Before(l.until[0]) {
		expired = true
		if len(l.cards) == 1 {
			l.hide()
			break
		}
		l.cards = l.cards[1:]
		l.until = l.until[1:]
	}
	fresh := l.events(n, timers, left, now)
	first := len(l.cards) == 0
	if len(fresh) > 0 {
		l.cards = append(l.cards, fresh...)
		for range fresh {
			l.until = append(l.until, now.Add(appearance.NoticeDuration))
		}
		if len(l.cards) > 3 {
			l.cards = l.cards[len(l.cards)-3:]
			l.until = l.until[len(l.until)-3:]
		}

	}
	if len(l.cards) == 0 {
		return
	}
	w, row := appearance.NoticeSize(n.Scale)
	h := int32(len(l.cards)) * row
	x, y, ok := appearance.HUDPlacement(n.Position, r.W, r.H, w, 3*row, r.W-w-16, 120)
	if !ok {
		l.hide()
		return
	}
	pos := winapi.POINT{X: r.X + x, Y: r.Y + y}
	if !expired && len(fresh) == 0 && pos == l.position && n.Scale == l.scale && n.Opacity == l.opacity {
		return
	}
	if l.window == 0 {
		class, _ := syscall.UTF16PtrFromString(className)
		instance, _, _ := winapi.GetModuleHandleW.Call(0)
		l.window, _, _ = winapi.CreateWindowExW.Call(winapi.WS_EX_LAYERED|winapi.WS_EX_TRANSPARENT|winapi.WS_EX_TOPMOST|winapi.WS_EX_TOOLWINDOW|winapi.WS_EX_NOACTIVATE, uintptr(unsafe.Pointer(class)), 0, winapi.WS_POPUP, 0, 0, uintptr(w), uintptr(h), 0, 0, instance, 0)
		if l.window == 0 {
			l.hide()
			return
		}
	}
	dc, bmp, old, bits := newSurface(screen, w, h)
	if bmp == 0 {
		l.hide()
		return
	}
	defer releaseSurface(dc, bmp, old)
	img := appearance.NoticeImage(l.cards)
	if n.Scale != 100 {
		scaled := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
	}
	dst := unsafe.Slice((*byte)(bits), len(img.Pix))
	for i := 0; i < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	size := winapi.SIZE{CX: w, CY: h}
	src := winapi.POINT{}
	blend := winapi.BLENDFUNCTION{BlendOp: winapi.AC_SRC_OVER, SourceConstantAlpha: appearance.OpacityAlpha(n.Opacity), AlphaFormat: winapi.AC_SRC_ALPHA}
	done, _, _ := winapi.UpdateLayeredWindow.Call(l.window, screen, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), winapi.ULW_ALPHA)
	if done == 0 {
		l.hide()
		return
	}
	l.position = pos
	l.scale, l.opacity = n.Scale, n.Opacity
	winapi.ShowWindow.Call(l.window, winapi.SW_SHOWNOACTIVATE)
	if first && n.Sound {
		winapi.MessageBeep.Call(0x40)
	}
}
