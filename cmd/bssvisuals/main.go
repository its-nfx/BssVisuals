package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/appstate"
	"bssvisuals/internal/hud"
	"bssvisuals/internal/indicator"
	"bssvisuals/internal/inventoryscan"
	"bssvisuals/internal/nativeui"
	"bssvisuals/internal/roblox"
	"bssvisuals/internal/winapi"
	"gioui.org/app"
)

const version = "0.1.0"

func main() {
	go func() {
		run()
		os.Exit(0)
	}()
	app.Main()
}

func run() {
	flag.Bool("fast", false, "legacy startup flag")
	flag.Bool("plain", false, "legacy startup flag")
	showVersion := flag.Bool("version", false, "print version and exit")
	demo := flag.Bool("demo", false, "show the running dot on the primary screen (UI test)")
	hudDemo := flag.Bool("hud-demo", false, "show the watermark HUD on the primary screen (UI test)")
	hudTop := flag.Int("hud-top", appearance.DefaultWatermarkTop, "watermark top offset in px from the Roblox client top")
	flag.Parse()

	if *showVersion {
		fmt.Println("BSS Visuals", version)
		return
	}

	winapi.SetDPIAware()

	if *demo {
		indicator.Run(indicator.Options{Duration: 10 * time.Second})
		return
	}

	if *hudDemo {
		hud.Run(hud.Options{Top: int32(*hudTop), Duration: 10 * time.Second, Sticker: hud.RandomSticker()})
		return
	}

	configDir := ""
	if dir, err := os.UserConfigDir(); err == nil {
		configDir = filepath.Join(dir, "BssVisuals")
		if err := appstate.PrepareConfigDir(configDir); err != nil {
			fmt.Printf("  [appstate] configuration folder unavailable: %v\n", err)
			configDir = ""
		}
	} else {
		fmt.Printf("  [appstate] configuration folder unavailable: %v\n", err)
	}
	hudUpdates := make(chan struct{}, 1)
	trayExit, stopTray, err := winapi.StartTray()
	if err != nil {
		fmt.Printf("  [tray] %v\n", err)
	} else {
		defer stopTray()
	}
	settings := appstate.New(int32(*hudTop), hudUpdates, hud.Stickers(), configDir, winapi.OpenFolder)
	settings.SetSessionStarted(0)
	controller := newSyncController(roblox.Find, robloxWindowExists, func(ctx context.Context, target uintptr, ready func()) {
		runGameOverlays(ctx, target, settings, hudUpdates, int32(*hudTop), ready)
	}, func(started int64) {
		settings.SetSessionStarted(started)
		select {
		case hudUpdates <- struct{}{}:
		default:
		}
	})
	defer controller.Close()
	settings.SetInventoryScanner(func(ctx context.Context) (map[string]int64, error) {
		target, gameCtx := controller.ActiveTarget()
		if target == 0 {
			return nil, fmt.Errorf("Enable Roblox Sync before scanning inventory.")
		}
		scanCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(gameCtx, cancel)
		defer stop()
		return inventoryscan.Scan(scanCtx, target, configDir)
	})
	configureAuto := func(enabled bool) {
		if enabled {
			controller.setDetector(inventoryscan.DetectBSS)
		} else {
			controller.setDetector(nil)
		}
	}
	nativeWindow := nativeui.NewWindow(hud.Logo(), nativeui.OverviewInfo{
		SetAutoSync: func(enabled bool) error {
			if err := settings.SetAutoSync(enabled); err != nil {
				return err
			}
			configureAuto(enabled)
			return nil
		},
		InventorySaved: settings.InventorySavedAt, ProfileName: settings.ProfileName, UsageCounts: settings.UsageCounts, RecordFeatureUse: settings.RecordFeatureUse,
		OpenDiscord:    func() bool { return winapi.OpenBrowser("https://discord.gg/6cjdnH5Usc") },
		ReadRobloxSync: controller.State, SetRobloxSync: controller.SetEnabled, Exit: settings.RequestExit,
	}, settings)
	controller.watchHotkey = nativeWindow.WatchRightCtrl
	configureAuto(settings.AutoSync())
	nativeWindow.Open()
	select {
	case <-trayExit:
	case <-settings.Exit():
	}
}
