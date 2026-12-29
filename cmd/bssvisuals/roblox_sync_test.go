//go:build windows

package main

import (
	"bssvisuals/internal/appearance"
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestAutoSyncLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := &syncController{ctx: ctx, cancel: cancel, target: 1, state: appearance.RobloxSyncState{Status: appearance.SyncReady},
		exists: func(h uintptr) bool { return h == 1 }, setStarted: func(int64) {}, runGame: func(ctx context.Context, _ uintptr, ready func()) { ready(); <-ctx.Done() }}
	defer c.Close()
	found, checked := true, true
	c.setDetector(func(uintptr) (bool, bool) { return found, checked })
	samples := func(n int, want string) {
		t.Helper()
		for range n {
			c.pollAuto()
		}
		waitSyncStatus(t, c, want)
	}
	samples(1, appearance.SyncDetecting)
	found = false
	samples(3, appearance.SyncWaiting)
	found = true
	samples(2, appearance.SyncActive)
	found = false
	samples(18, appearance.SyncActive)
	checked = false
	samples(25, appearance.SyncActive)
	checked = true
	samples(5, appearance.SyncActive)
	found = true
	if err := c.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	waitSyncStatus(t, c, appearance.SyncReady)
	samples(30, appearance.SyncReady)
	if !c.State().ToggleAvailable() {
		t.Fatal("manual restart disabled")
	}
	found = false
	samples(20, appearance.SyncWaiting)
	found = true
	samples(2, appearance.SyncActive)
	found = false
	samples(20, appearance.SyncWaiting)
	c.setDetector(nil)
	found = true
	samples(20, appearance.SyncReady)
	if err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	waitSyncStatus(t, c, appearance.SyncActive)
}

func TestManualSyncDuringDetection(t *testing.T) {
	for _, status := range []string{appearance.SyncDetecting, appearance.SyncWaiting} {
		t.Run(status, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			c := &syncController{ctx: ctx, cancel: cancel, target: 1, state: appearance.RobloxSyncState{Status: appearance.SyncReady},
				exists: func(h uintptr) bool { return h == 1 }, setStarted: func(int64) {}, runGame: func(ctx context.Context, _ uintptr, ready func()) { ready(); <-ctx.Done() }}
			defer c.Close()
			c.setDetector(func(uintptr) (bool, bool) { return false, true })
			if status == appearance.SyncWaiting {
				c.pollAuto()
			}
			if state := c.State(); state.Status != status || !state.ToggleAvailable() {
				t.Errorf("manual switch unavailable: %+v", state)
			}
			if err := c.SetEnabled(true); err != nil {
				t.Fatal(err)
			}
			waitSyncStatus(t, c, appearance.SyncActive)
			for range 30 {
				c.pollAuto()
			}
			if target, _ := c.ActiveTarget(); target != 1 {
				t.Fatal("missing labels disconnected manual session")
			}
			if err := c.SetEnabled(false); err != nil {
				t.Fatal(err)
			}
			waitSyncStatus(t, c, appearance.SyncReady)
		})
	}
}

func TestRobloxSyncLifecycle(t *testing.T) {
	var target atomic.Uintptr
	var searches atomic.Int32
	var started atomic.Int64
	ready := make(chan func(), 4)
	c := newSyncController(func() uintptr { searches.Add(1); return target.Load() }, func(hwnd uintptr) bool { return hwnd != 0 && hwnd == target.Load() }, func(ctx context.Context, _ uintptr, connected func()) { ready <- connected; <-ctx.Done() }, started.Store)
	defer c.Close()
	if c.SetEnabled(true) == nil {
		t.Fatal("sync enabled without Roblox")
	}
	target.Store(123)
	c.poll(time.Now())
	if c.State().Status != appearance.SyncReady {
		t.Fatalf("found: %+v", c.State())
	}
	before := searches.Load()
	c.poll(time.Now().Add(time.Second))
	if searches.Load() != before {
		t.Fatal("known window was enumerated too quickly")
	}
	if err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if c.State().Status != appearance.SyncConnecting {
		t.Fatal("missing connecting state")
	}
	if active, _ := c.ActiveTarget(); active != 0 {
		t.Fatal("scanner enabled before connecting")
	}
	select {
	case connected := <-ready:
		connected()
	case <-time.After(time.Second):
		t.Fatal("game did not start")
	}
	if c.State().Status != appearance.SyncActive || started.Load() == 0 {
		t.Fatal("sync did not activate")
	}
	active, gameCtx := c.ActiveTarget()
	if active != 123 {
		t.Fatal("wrong scanner target")
	}
	c.SetEnabled(false)
	if gameCtx.Err() == nil || started.Load() != 0 {
		t.Fatal("disconnect did not cancel game and reset timer")
	}
	waitSyncStatus(t, c, appearance.SyncReady)
	if err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	select {
	case connected := <-ready:
		connected()
	case <-time.After(time.Second):
		t.Fatal("second game did not start")
	}
	target.Store(0)
	c.poll(time.Now())
	waitSyncStatus(t, c, appearance.SyncNotDetected)
	if active, _ := c.ActiveTarget(); active != 0 {
		t.Fatal("closed game still usable")
	}
	// Waiting until old workers finish is required before detecting a replacement.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		done := c.game == nil
		c.mu.Unlock()
		if done {
			break
		}
		time.Sleep(time.Millisecond)
	}
	target.Store(456)
	c.poll(time.Now())
	waitSyncStatus(t, c, appearance.SyncReady)
	select {
	case <-ready:
		t.Fatal("replacement connected automatically")
	default:
	}
}

func waitSyncStatus(t *testing.T, c *syncController, status string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if c.State().Status == status {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("state=%+v want %s", c.State(), status)
}

func TestHotkeyOnlyDuringActiveSync(t *testing.T) {
	const target = 42
	ready := make(chan func(), 1)
	c := newSyncController(func() uintptr { return target }, func(h uintptr) bool { return h == target },
		func(ctx context.Context, _ uintptr, connected func()) {
			ready <- connected
			<-ctx.Done()
		}, func(int64) {})
	defer c.Close()
	started := make(chan uintptr, 2)
	stopped := make(chan struct{}, 2)
	c.watchHotkey = func(ctx context.Context, h uintptr) {
		started <- h
		<-ctx.Done()
		stopped <- struct{}{}
	}
	waitSyncStatus(t, c, appearance.SyncReady)
	for range 2 {
		if err := c.SetEnabled(true); err != nil {
			t.Fatal(err)
		}
		var connected func()
		select {
		case connected = <-ready:
		case <-time.After(time.Second):
			t.Fatal("game did not start")
		}
		if len(started) != 0 {
			t.Fatal("hotkey started outside active sync or more than once")
		}
		connected()
		connected()
		select {
		case h := <-started:
			if h != target || c.State().Status != appearance.SyncActive {
				t.Fatal("hotkey bound to wrong session")
			}
		case <-time.After(time.Second):
			t.Fatal("hotkey did not start")
		}
		if err := c.SetEnabled(false); err != nil {
			t.Fatal(err)
		}
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("hotkey outlived sync")
		}
		waitSyncStatus(t, c, appearance.SyncReady)
	}
}
