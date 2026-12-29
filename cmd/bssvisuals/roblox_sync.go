//go:build windows

package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/appstate"
	"bssvisuals/internal/hud"
	"bssvisuals/internal/indicator"
	"bssvisuals/internal/overlay"
	"bssvisuals/internal/roblox"
	"bssvisuals/internal/winapi"
)

const (
	searchInterval         = 500 * time.Millisecond
	detectedSearchInterval = 15 * time.Second
)

type gameConnection struct {
	manual   bool
	target   uintptr
	ctx      context.Context
	cancel   context.CancelFunc
	deadline time.Time
	failure  string
}

// syncController разделяет обнаруженное окно и фактически подключённую
// игровую сессию. Ручной и автоматический запуск используют одну сессию.
type syncController struct {
	auto        autoDetection
	detect      func(uintptr) (bool, bool)
	mu          sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	state       appearance.RobloxSyncState
	target      uintptr
	game        *gameConnection
	closed      bool
	lastSearch  time.Time
	find        func() uintptr
	exists      func(uintptr) bool
	runGame     func(context.Context, uintptr, func())
	setStarted  func(int64)
	watchHotkey func(context.Context, uintptr)
}

func newSyncController(find func() uintptr, exists func(uintptr) bool, runGame func(context.Context, uintptr, func()), setStarted func(int64)) *syncController {
	ctx, cancel := context.WithCancel(context.Background())
	c := &syncController{ctx: ctx, cancel: cancel, find: find, exists: exists, runGame: runGame, setStarted: setStarted, state: appearance.RobloxSyncState{Status: appearance.SyncNotDetected}}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(searchInterval)
		defer ticker.Stop()
		for {
			c.poll(time.Now())
			c.pollAuto()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return c
}

func (c *syncController) State() appearance.RobloxSyncState {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.state
	state.AutoSync = c.detect != nil
	if state.AutoSync && state.Status == appearance.SyncReady && state.Message == "" {
		switch {
		case c.auto.paused:
			state.Message = "Auto Sync paused until you rejoin BSS or sync manually."
		case c.auto.misses > 0:
			state.Status = appearance.SyncWaiting
		default:
			state.Status = appearance.SyncDetecting
		}
	}
	return state
}

type autoDetection struct {
	hits, misses int
	paused       bool
}

func (c *syncController) setDetector(detect func(uintptr) (bool, bool)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.detect = detect
	c.auto = autoDetection{}
}

func (c *syncController) pollAuto() {
	c.mu.Lock()
	detect, target, game := c.detect, c.target, c.game
	if c.closed || detect == nil || target == 0 || (game != nil && game.manual) || (c.state.Status != appearance.SyncReady && c.state.Status != appearance.SyncActive) {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	found, checked := detect(target)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.detect == nil || c.target != target || c.game != game || (game != nil && game.ctx.Err() != nil) {
		return
	}
	// Alt+Tab, сворачивание и ошибка захвата не означают выход из BSS.
	if !checked {
		c.auto.hits, c.auto.misses = 0, 0
		return
	}
	if found {
		c.auto.misses = 0
		c.auto.hits++
		if c.auto.hits >= 2 && game == nil && !c.auto.paused && c.state.Message == "" {
			_ = c.setEnabledLocked(true)
		}
		return
	}
	c.auto.hits = 0
	c.auto.misses++
	// Короткие перекрытия плашек не должны прерывать текущую сессию.
	const exitSamples = 10 * time.Second / searchInterval
	if c.auto.misses >= int(exitSamples) {
		c.auto.paused = false
		c.state.Message = ""
		if game != nil {
			_ = c.setEnabledLocked(false)
		}
	}
}

func (c *syncController) poll(now time.Time) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.target != 0 && !c.exists(c.target) {
		c.auto = autoDetection{}
		c.target = 0
		c.state = appearance.RobloxSyncState{Status: appearance.SyncNotDetected}
		c.setStarted(0)
		if c.game != nil {
			c.game.cancel()
		}
	}
	if c.game != nil && c.state.Status == appearance.SyncConnecting && !now.Before(c.game.deadline) {
		c.game.failure = "Roblox Sync timed out. Try again."
		c.state.Status = appearance.SyncDisconnecting
		c.game.cancel()
	}
	if c.game != nil || (c.target != 0 && now.Sub(c.lastSearch) < detectedSearchInterval) {
		c.mu.Unlock()
		return
	}
	c.lastSearch = now
	c.mu.Unlock()
	// Снимок процессов и перечисление окон не удерживают mutex интерфейса.
	target := c.find()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.game != nil {
		return
	}
	if target != 0 && !c.exists(target) {
		target = 0
	}
	if target == c.target {
		return
	}
	c.target = target
	c.auto = autoDetection{}
	c.state = appearance.RobloxSyncState{Status: appearance.SyncNotDetected}
	if target != 0 {
		c.state.Status = appearance.SyncReady
	}
}

func (c *syncController) SetEnabled(enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.detect != nil && (enabled || c.state.Enabled()) {
		c.auto = autoDetection{paused: !enabled}
	}
	previous := c.game
	err := c.setEnabledLocked(enabled)
	if enabled && err == nil && previous == nil {
		// Только окно Roblox или пользователь завершают ручную сессию.
		c.game.manual = true
	}
	return err
}

func (c *syncController) setEnabledLocked(enabled bool) error {
	if c.closed {
		return fmt.Errorf("BSS Visuals is closing.")
	}
	if !enabled {
		if c.game != nil && c.state.Enabled() {
			c.state = appearance.RobloxSyncState{Status: appearance.SyncDisconnecting}
			c.setStarted(0)
			c.game.cancel()
		}
		return nil
	}
	if c.state.Enabled() {
		return nil
	}
	if c.game != nil {
		return fmt.Errorf("Please wait for the previous connection to close.")
	}
	if c.target == 0 || !c.exists(c.target) {
		c.target = 0
		c.state = appearance.RobloxSyncState{Status: appearance.SyncNotDetected}
		return fmt.Errorf("Roblox is not detected.")
	}
	ctx, cancel := context.WithCancel(c.ctx)
	game := &gameConnection{target: c.target, ctx: ctx, cancel: cancel, deadline: time.Now().Add(15 * time.Second)}
	c.game = game
	c.state = appearance.RobloxSyncState{Status: appearance.SyncConnecting}
	c.wg.Add(1)
	go c.run(game)
	return nil
}

func (c *syncController) run(game *gameConnection) {
	defer c.wg.Done()
	c.runGame(game.ctx, game.target, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.game != game || game.ctx.Err() != nil || !c.exists(game.target) {
			return
		}
		if c.state.Status != appearance.SyncConnecting {
			return
		}
		started := time.Now().UnixMilli()
		c.state = appearance.RobloxSyncState{Status: appearance.SyncActive, Started: started}
		c.setStarted(started)
		// Клавиша доступна с первого кадра HUD до отмены именно этой сессии.
		if watch := c.watchHotkey; watch != nil {
			c.wg.Go(func() { watch(game.ctx, game.target) })
		}
	})
	c.mu.Lock()
	defer c.mu.Unlock()
	failed := game.ctx.Err() == nil
	game.cancel()
	if c.game != game {
		return
	}
	c.game = nil
	c.setStarted(0)
	if c.target != 0 && !c.exists(c.target) {
		c.target = 0
	}
	c.state = appearance.RobloxSyncState{Status: appearance.SyncNotDetected}
	if c.target != 0 {
		c.state.Status = appearance.SyncReady
		if game.failure != "" {
			c.state.Message = game.failure
		} else if failed {
			c.state.Message = "Could not sync. Try again."
		}
	}
}

func (c *syncController) ActiveTarget() (uintptr, context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.game == nil || c.state.Status != appearance.SyncActive || c.game.ctx.Err() != nil || !c.exists(c.game.target) {
		return 0, nil
	}
	return c.game.target, c.game.ctx
}

func (c *syncController) Close() {
	c.mu.Lock()
	c.closed = true
	c.cancel()
	c.mu.Unlock()
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func runGameOverlays(parent context.Context, target uintptr, settings *appstate.Session, hudUpdates chan struct{}, top int32, ready func()) {
	if parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	dotUpdates := make(chan struct{}, 1)
	stopWatch := roblox.WatchWindow(target, hudUpdates, dotUpdates)
	buffs := hud.NewBuffSource(overlay.BuffIcons())
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait(); stopWatch() }()
	workers.Add(2)
	go func() {
		defer workers.Done()
		indicator.Run(indicator.Options{Target: target, WindowUpdates: dotUpdates, Stop: ctx.Done(), Accent: func() string { return settings.Watermark().Accent }})
	}()
	go func() {
		defer workers.Done()
		overlay.RunPrecision(target, settings.Watermark, ctx.Done(), buffs.Publish)
	}()
	hud.Run(hud.Options{Target: target, Top: top, WindowUpdates: hudUpdates, Stop: ctx.Done(), Watermark: settings.Watermark, Buffs: buffs, OnReady: ready})
}

func robloxWindowExists(target uintptr) bool { v, _, _ := winapi.IsWindow.Call(target); return v != 0 }
