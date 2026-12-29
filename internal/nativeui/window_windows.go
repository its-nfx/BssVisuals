//go:build windows

package nativeui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"bssvisuals/internal/appstate"
	"bssvisuals/internal/overlay"
	"bssvisuals/internal/winapi"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
)

// Window управляет окном настроек Gio и панелью отладки интерфейса.
type Window struct {
	mu           sync.Mutex
	main         *app.Window
	tester       *app.Window
	hwnd         uintptr
	returnToGame chan struct{}
	testerHWND   uintptr
	paired       bool
	logo         []byte
	choice       fontChoice
	motion       motionChoice
	overview     OverviewInfo
	watermark    *appstate.Session
}

func NewWindow(logo []byte, overview OverviewInfo, watermark *appstate.Session) *Window {
	return &Window{logo: logo, choice: defaultFontChoice(), motion: defaultMotionChoice(), overview: overview, watermark: watermark}
}

func (w *Window) Open() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.main == nil {
		w.main = new(app.Window)
		w.paired = false
		go w.run(w.main)
	} else if w.hwnd != 0 {
		raiseWindow(w.hwnd)
	}
	w.openDebugPanelLocked()
}

func (w *Window) openDebugPanel() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.openDebugPanelLocked()
}

// WatchRightCtrl работает только в течение активного Roblox Sync.
func (w *Window) WatchRightCtrl(ctx context.Context, game uintptr) {
	const interval = 12 * time.Millisecond
	ticks := time.NewTicker(interval)
	defer ticks.Stop()
	key := ctrlState{held: winapi.RightCtrlHeld()}
	var quick quickSettings
	defer quick.reset()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
			now := time.Now()
			// SW_RESTORE асинхронный: не снимаем закрепление во время восстановления.
			if !now.Before(key.resume) {
				quick.check(game)
			}
			if key.pressed(winapi.RightCtrlHeld(), now) && ctx.Err() == nil {
				w.toggleFocus(ctx, game, &quick)
				key.resume = time.Now().Add(200 * time.Millisecond)
			}
		}
	}
}

type ctrlState struct {
	held   bool
	resume time.Time
}

func (k *ctrlState) pressed(down bool, now time.Time) bool {
	pressed := down && !k.held && !now.Before(k.resume)
	k.held = down
	return pressed
}

// Режим живёт в обработчике одной сессии, независимо от обычного запуска Gio.
type quickSettings struct {
	hwnd uintptr
}

func (q *quickSettings) reset() {
	if q.hwnd != 0 {
		winapi.QuickSettings(q.hwnd, false)
		q.hwnd = 0
	}
}

func (q *quickSettings) keep(front, game uintptr, minimized bool) bool {
	return q.hwnd != 0 && !minimized && (front == q.hwnd || front == game)
}

func (q *quickSettings) check(game uintptr) {
	if q.hwnd == 0 {
		return
	}
	iconic, _, _ := winapi.IsIconic.Call(q.hwnd)
	if !q.keep(winapi.ForegroundRoot(), game, iconic != 0) {
		q.reset()
	}
}

func (w *Window) toggleFocus(ctx context.Context, game uintptr, quick *quickSettings) {
	front := winapi.ForegroundRoot()
	w.mu.Lock()
	hwnd, main := w.hwnd, w.main
	w.mu.Unlock()
	if hwnd == 0 || main == nil || game == 0 {
		return
	}
	switch front {
	case game:
		if quick.hwnd == hwnd {
			// После клика по инвентарю фокус уже у игры.
			quick.reset()
			winapi.MinimizeInactive(hwnd)
			return
		}
		if winapi.SwitchFocus(game, hwnd) {
			quick.hwnd = hwnd
			winapi.QuickSettings(hwnd, true)
			main.Invalidate()
		}
	case hwnd:
		// Gio только подтверждает сохранение ввода. Переключение остаётся
		// в одном обработчике даже при нескольких быстрых нажатиях.
		done := make(chan struct{})
		w.mu.Lock()
		w.returnToGame = done
		w.mu.Unlock()
		main.Invalidate()
		if !w.waitForFrame(ctx, done, 500*time.Millisecond) {
			return
		}
		if ctx.Err() == nil && winapi.SwitchFocus(hwnd, game) {
			quick.reset()
			winapi.MinimizeInactive(hwnd)
		}
	}
}

func (w *Window) waitForFrame(ctx context.Context, done chan struct{}, timeout time.Duration) bool {
	select {
	case <-done:
		return true
	case <-ctx.Done():
	case <-time.After(timeout):
	}
	// Опоздавший кадр не должен сворачивать окно после восстановления Sync.
	w.mu.Lock()
	if w.returnToGame == done {
		w.returnToGame = nil
	}
	w.mu.Unlock()
	return false
}

func (w *Window) openDebugPanelLocked() {
	if w.tester == nil {
		w.tester = new(app.Window)
		w.paired = false
		go w.runTester(w.tester)
	} else if w.testerHWND != 0 {
		raiseWindow(w.testerHWND)
	}
}

func raiseWindow(hwnd uintptr) {
	if minimized, _, _ := winapi.IsIconic.Call(hwnd); minimized != 0 {
		winapi.ShowWindowAsync.Call(hwnd, winapi.SW_RESTORE)
	}
	if ok, _, _ := winapi.SetForegroundWindow.Call(hwnd); ok == 0 {
		winapi.FlashTaskbar(hwnd, true)
	}
}

func (w *Window) run(window *app.Window) {
	defer func() {
		w.mu.Lock()
		w.hwnd = 0
		w.main = nil
		tester := w.tester
		w.mu.Unlock()
		if tester != nil {
			tester.Invalidate()
		}
	}()
	window.Option(app.Title("BSS Visuals · Native UI (Beta)"), app.Size(1040, 620),
		app.MinSize(nativeMinWidth, 480), app.Decorated(false))
	ui := newShell(w.logo)
	ui.openDebugPanel = w.openDebugPanel
	ui.startOpening = true
	ui.overviewUI.info = w.overview
	ui.watermarkUI.connection = w.watermark
	ui.buffUI.setIcons(overlay.BuffIcons())
	ui.watermarkUI.invalidate = window.Invalidate
	ui.watermarkUI.chooseFile = func() (string, error) {
		w.mu.Lock()
		hwnd := w.hwnd
		w.mu.Unlock()
		return winapi.ChooseImageFile(hwnd)
	}
	ui.configsUI.chooseImport = func() (string, error) {
		w.mu.Lock()
		hwnd := w.hwnd
		w.mu.Unlock()
		return winapi.ChooseProfileFile(hwnd, false, "")
	}
	ui.configsUI.chooseExport = func(name string) (string, error) {
		w.mu.Lock()
		hwnd := w.hwnd
		w.mu.Unlock()
		return winapi.ChooseProfileFile(hwnd, true, name)
	}
	ui.configsUI.invalidate = window.Invalidate
	var ops op.Ops
	for {
		switch event := window.Event().(type) {
		case app.Win32ViewEvent:
			w.mu.Lock()
			w.hwnd = event.HWND
			w.placePair()
			w.mu.Unlock()
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			w.mu.Lock()
			choice := w.choice
			motion := w.motion
			back := w.returnToGame
			w.returnToGame = nil
			w.mu.Unlock()
			ui.setFont(choice)
			ui.motion = motion
			action := ui.update(gtx)
			if back != nil && action == 0 {
				ui.watermarkUI.commitText(true)
				ui.commitHUDCoordFields(gtx)
			}
			ui.layout(gtx)
			event.Frame(&ops)
			if action != 0 {
				window.Perform(action)
			} else if back != nil {
				close(back)
			}
		case app.DestroyEvent:
			if event.Err != nil {
				fmt.Printf("  [nativeui] %v\n", event.Err)
			}
			if w.overview.Exit != nil {
				w.overview.Exit()
			}
			return
		}
	}
}

func (w *Window) placePair() {
	if !w.paired && w.hwnd != 0 && w.testerHWND != 0 {
		w.paired = true
		winapi.PlaceWindowPair(w.hwnd, w.testerHWND)
	}
}

func (w *Window) runTester(window *app.Window) {
	defer func() {
		w.mu.Lock()
		w.testerHWND = 0
		w.tester = nil
		w.mu.Unlock()
	}()
	window.Option(app.Title("BSS Visuals · Debug Panel"), app.Size(380, 780), app.MinSize(340, 400))
	w.mu.Lock()
	debug := newDebugPanel(w.choice, w.motion)
	w.mu.Unlock()
	var ops op.Ops
	for {
		switch event := window.Event().(type) {
		case app.Win32ViewEvent:
			w.mu.Lock()
			w.testerHWND = event.HWND
			w.placePair()
			w.mu.Unlock()
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			choice, motion := debug.layout(gtx)
			event.Frame(&ops)
			w.mu.Lock()
			changed := choice != w.choice || motion != w.motion
			w.choice = choice
			w.motion = motion
			main := w.main
			w.mu.Unlock()
			if changed && main != nil {
				main.Invalidate()
			}
		case app.DestroyEvent:
			if event.Err != nil {
				fmt.Printf("  [nativeui debug] %v\n", event.Err)
			}
			return
		}
		w.mu.Lock()
		mainClosed := w.main == nil
		w.mu.Unlock()
		if mainClosed {
			window.Perform(system.ActionClose)
		}
	}
}
