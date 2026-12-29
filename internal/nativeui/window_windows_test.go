//go:build windows

package nativeui

import (
	"context"
	"os"
	"testing"
	"time"

	"bssvisuals/internal/appstate"
	"bssvisuals/internal/roblox"
	"bssvisuals/internal/winapi"
	"gioui.org/app"
)

func TestRightCtrlHeldOnConnect(t *testing.T) {
	key := ctrlState{held: true}
	for i, down := range []bool{true, true, false, true, true, true, false, true, false} {
		if key.pressed(down, time.Now()) != (i == 3 || i == 7) {
			t.Fatalf("unexpected toggle at sample %d", i)
		}
	}
}

func TestRightCtrlSpam(t *testing.T) {
	start := time.Now()
	k := ctrlState{resume: start.Add(200 * time.Millisecond)}
	for i := range 19 {
		if k.pressed(i%2 == 0, start.Add(time.Duration(i)*10*time.Millisecond)) {
			t.Fatal("accepted repeated press during switch")
		}
	}
	if k.pressed(true, start.Add(time.Second)) || k.pressed(false, start.Add(time.Second)) || !k.pressed(true, start.Add(time.Second)) {
		t.Fatal("expected a fresh press after cooldown")
	}
}

func TestRightCtrlFrameRecovery(t *testing.T) {
	w := new(Window)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, c := range []context.Context{ctx, context.Background()} {
		late := make(chan struct{})
		w.returnToGame = late
		if w.waitForFrame(c, late, time.Millisecond) || w.returnToGame != nil {
			t.Fatal("pending switch left behind")
		}
		close(late)
		next := make(chan struct{})
		close(next)
		if !w.waitForFrame(context.Background(), next, time.Second) {
			t.Fatal("next switch blocked")
		}
	}
}

// Ручная проверка с запущенной игрой, без отправки ввода.
func TestRightCtrlDesktop(t *testing.T) {
	if os.Getenv("BSS_TEST_FOCUS") != "1" {
		t.Skip("requires interactive desktop")
	}
	game := roblox.Find()
	if game == 0 || game != winapi.ForegroundRoot() {
		t.Skip("requires foreground Roblox")
	}
	w := NewWindow(nil, OverviewInfo{}, appstate.New(100, nil, nil, t.TempDir(), nil))
	w.main = new(app.Window)
	go w.run(w.main)
	wait := func(label string, ready func() bool) {
		start := time.Now()
		for !ready() {
			if time.Since(start) > 4*time.Second {
				t.Fatalf("%s timeout, foreground %v", label, winapi.ForegroundRoot())
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Log(label, time.Since(start))
	}
	var main uintptr
	wait("open", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		main = w.hwnd
		return main != 0
	})
	if winapi.ForegroundRoot() == main {
		raiseWindow(game)
	}
	wait("game", func() bool { return winapi.ForegroundRoot() == game })
	var quick quickSettings
	defer quick.reset()
	for range 3 {
		w.toggleFocus(context.Background(), game, &quick)
		wait("Gio", func() bool {
			iconic, _, _ := winapi.IsIconic.Call(main)
			return iconic == 0 && winapi.ForegroundRoot() == main
		})
		w.toggleFocus(context.Background(), game, &quick)
		wait("back", func() bool {
			iconic, _, _ := winapi.IsIconic.Call(main)
			return iconic != 0 && winapi.ForegroundRoot() == game
		})
	}
}

func TestQuickSettingsScope(t *testing.T) {
	q := quickSettings{hwnd: 10}
	if !q.keep(10, 20, false) || !q.keep(20, 20, false) {
		t.Fatal("clicking either window must keep the panel pinned")
	}
	if q.keep(30, 20, false) || q.keep(0, 20, false) || q.keep(20, 20, true) {
		t.Fatal("panel must unpin outside the pair or when minimized")
	}
}
