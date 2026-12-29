package appstate

import (
	"bssvisuals/internal/appearance"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAutoSyncSetting(t *testing.T) {
	dir := t.TempDir()
	open := func() *Session { return New(100, nil, nil, dir, nil) }
	s := open()
	if !s.AutoSync() {
		t.Fatal("not enabled on first launch")
	}
	if err := s.SetAutoSync(false); err != nil {
		t.Fatal(err)
	}
	s = open()
	if err := s.LoadProfile(defaultProfileName); err != nil {
		t.Fatal(err)
	}
	if s.AutoSync() || s.ProfileName() != defaultProfileName || open().AutoSync() {
		t.Fatal("profile changed global setting")
	}
	if err := s.SetAutoSync(true); err != nil || !open().AutoSync() {
		t.Fatal("enable", err)
	}
}

func TestBSSVConfigMigration(t *testing.T) {
	dir := t.TempDir()
	start := func() *Session {
		t.Helper()
		s := New(100, nil, nil, dir, nil)

		return s
	}
	start()

	current := filepath.Join(dir, "Current.bssv")
	profiles := filepath.Join(dir, "Profiles")
	defaultPath := filepath.Join(profiles, "Default.bssv")
	data, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	defaultData, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatal(err)
	}
	var config savedConfig
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	config.Text = "Legacy current"
	legacyData, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(current, filepath.Join(dir, "Current.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Current.json"), legacyData, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(defaultPath, filepath.Join(profiles, "Default.json")); err != nil {
		t.Fatal(err)
	}
	// Два одноимённых профиля должны сохраниться с разными именами.
	for name, content := range map[string][]byte{
		"Farm.bssv": data, "Farm.json": legacyData, "notes.json": []byte(`{"note":"keep"}`),
	} {
		if err := os.WriteFile(filepath.Join(profiles, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Usage.json", "CraftingInventory.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	migrated := start()
	if migrated.Watermark().Text != "Legacy current" {
		t.Fatal("legacy Current.json was not loaded")
	}

	for path, want := range map[string][]byte{
		current: legacyData, defaultPath: defaultData, filepath.Join(profiles, "Farm.bssv"): data,
		filepath.Join(profiles, "Farm (legacy 1).bssv"): legacyData,
		filepath.Join(profiles, "notes.json"):           []byte(`{"note":"keep"}`),
		filepath.Join(dir, "Usage.json"):                []byte("{}"), filepath.Join(dir, "CraftingInventory.json"): []byte("{}"),
	} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("unexpected migrated data in %s: %v", filepath.Base(path), err)
		}
	}
	for _, path := range []string{filepath.Join(dir, "Current.json"), filepath.Join(profiles, "Default.json"), filepath.Join(profiles, "Farm.json")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("legacy config was not renamed: %s (%v)", path, err)
		}
	}
	restarted := start()
	if restarted.Watermark().Text != "Legacy current" {
		t.Fatal("BSSV current was not restored")
	}

	// Старый EXE мог снова создать Current.json; текущий BSSV имеет приоритет.
	legacyCurrent := filepath.Join(dir, "Current.json")
	if err := os.WriteFile(legacyCurrent, data, 0600); err != nil {
		t.Fatal(err)
	}
	if got := start().Watermark().Text; got != "Legacy current" {
		t.Fatalf("legacy duplicate replaced current BSSV: %s", got)
	}
	if got, err := os.ReadFile(legacyCurrent); err != nil || !bytes.Equal(got, data) {
		t.Fatal("legacy duplicate was modified")
	}
}

func TestSharedLibraryMigration(t *testing.T) {
	dir := t.TempDir()
	const photon = "data:image/webp;base64,AA=="
	const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aP1sAAAAASUVORK5CYII="
	builtins := map[string]string{"Photon Bee": photon}
	start := func() *Session {
		t.Helper()
		session := New(100, nil, builtins, dir, nil)

		return session
	}
	session := start()
	if name := session.ProfileName(); name != defaultProfileName {
		t.Fatalf("new profile name = %s", name)
	}
	if err := session.UploadImage("Pixel.png", pixel); err != nil {
		t.Fatal(err)
	}
	if err := session.PinImage("custom-1"); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != currentConfigName {
		t.Fatalf("changed image profile name = %s", name)
	}
	if err := session.EditProfile("create", "Farm.bssv", ""); err != nil {
		t.Fatal(err)
	}
	if session.ProfileName() != currentConfigName || session.LibrarySnapshot().Pinned != "custom-1" {
		t.Fatal("creating a profile changed the live HUD")
	}
	fresh, err := os.ReadFile(filepath.Join(dir, "Profiles", "Farm.bssv"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := decodeConfig(fresh); err != nil || cfg.Pinned != "Photon Bee" {
		t.Fatalf("expected a fresh profile with Photon Bee, got %q: %v", cfg.Pinned, err)
	}
	if err := session.EditProfile("save", "Farm.bssv", ""); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != "Farm.bssv" {
		t.Fatalf("saved profile name = %s", name)
	}

	currentPath := filepath.Join(dir, currentConfigName)
	data, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	var config savedConfig
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	// Воспроизводим старый формат до переноса библиотеки.
	config.Images = []savedImage{{ID: "Photon Bee", Name: "Photon Bee"}, {ID: "custom-1", Name: "Pixel.png"}}
	config.NextID = 1
	data, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(currentPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "library", "index.json")); err != nil {
		t.Fatal(err)
	}
	session = start()
	if snapshot := session.LibrarySnapshot(); len(snapshot.Images) != 2 || snapshot.Pinned != "custom-1" || snapshot.Sticker != pixel {
		t.Fatalf("migration lost library: %+v", snapshot)
	}
	if name := session.ProfileName(); name != "Farm.bssv" {
		t.Fatalf("restarted profile name = %s", name)
	}
	checkConfig := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || bytes.Contains(data, []byte(`"images"`)) || bytes.Contains(data, []byte(`"nextImageId"`)) || bytes.Contains(data, []byte("data:image")) {
			t.Fatalf("library metadata in %s: %s (%v)", path, data, err)
		}
		return data
	}
	current := checkConfig(currentPath)
	checkConfig(filepath.Join(dir, "Profiles", "Farm.bssv"))
	if err := session.UploadImage("Other.png", pixel); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(current, checkConfig(currentPath)) {
		t.Fatal("unselected upload rewrote the current config")
	}
	if name := session.ProfileName(); name != "Farm.bssv" {
		t.Fatalf("unselected upload altered profile name = %s", name)
	}
	if _, err := session.UpdateHUD(HUDChange{Glow: new(true)}); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != currentConfigName {
		t.Fatalf("edited profile name = %s", name)
	}
	if _, err := session.UpdateHUD(HUDChange{Glow: new(false)}); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != "Farm.bssv" {
		t.Fatalf("restored profile name = %s", name)
	}
	if err := session.EditProfile("rename", "Farm.bssv", "Red.bssv"); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != "Red.bssv" {
		t.Fatalf("renamed profile name = %s", name)
	}
	if err := session.LoadProfile("Default.bssv"); err != nil {
		t.Fatal(err)
	}
	if snapshot := session.LibrarySnapshot(); len(snapshot.Images) != 3 || snapshot.Sticker != photon {
		t.Fatalf("profile load changed shared library: %+v", snapshot)
	}
	if err := session.DeleteImage("custom-1"); err != nil {
		t.Fatal(err)
	}
	if err := session.LoadProfile("Red.bssv"); err != nil {
		t.Fatal(err)
	}
	if snapshot := session.LibrarySnapshot(); len(snapshot.Images) != 2 || snapshot.Pinned != "Photon Bee" || snapshot.Sticker != photon {
		t.Fatalf("missing image fallback: %+v", snapshot)
	}

	session = start()
	if snapshot := session.LibrarySnapshot(); len(snapshot.Images) != 2 || snapshot.Pinned != "Photon Bee" {
		t.Fatalf("restart lost shared library: %+v", snapshot)
	}
	if name := session.ProfileName(); name != currentConfigName {
		t.Fatalf("unavailable image profile name = %s", name)
	}
	if err := session.EditProfile("save", "Red.bssv", ""); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != "Red.bssv" {
		t.Fatalf("resaved fallback profile name = %s", name)
	}
	if err := session.EditProfile("delete", "Red.bssv", ""); err != nil {
		t.Fatal(err)
	}
	if name := session.ProfileName(); name != currentConfigName {
		t.Fatalf("deleted profile name = %s", name)
	}

	session = start()
	if name := session.ProfileName(); name != currentConfigName {
		t.Fatalf("deleted profile name after restart = %s", name)
	}
}

func TestFeatureUsage(t *testing.T) {
	dir := t.TempDir()
	start := func() *Session {
		t.Helper()
		session := New(100, nil, nil, dir, nil)

		return session
	}
	session := start()
	if session.RecordFeatureUse("unknown") == nil {
		t.Fatal("accepted invalid feature")
	}
	if err := session.RecordFeatureUse("visuals/hud"); err != nil {
		t.Fatal(err)
	}
	if err := session.RecordFeatureUse("visuals/hud"); err != nil {
		t.Fatal(err)
	}
	if err := session.RecordFeatureUse("config"); err != nil {
		t.Fatal(err)
	}
	counts := session.UsageCounts()
	if counts["visuals/hud"] != 2 || counts["config"] != 1 || len(counts) != 2 {
		t.Fatalf("unexpected usage: %v", counts)
	}
	counts["config"] = 100
	if session.UsageCounts()["config"] != 1 {
		t.Fatal("snapshot must not expose mutable counters")
	}

	restored := start().UsageCounts()
	if restored["visuals/hud"] != 2 || restored["config"] != 1 || len(restored) != 2 {
		t.Fatalf("usage was not restored: %v", restored)
	}
}

func TestWatermarkSession(t *testing.T) {
	configDir := t.TempDir()
	builtins := map[string]string{
		"Bee": "data:image/webp;base64,AA==", "Bear": "data:image/webp;base64,AQ==",
	}
	session := New(58, nil, builtins, configDir, nil)

	profilesDir := filepath.Join(configDir, "Profiles")
	for _, folder := range []string{profilesDir, filepath.Join(configDir, "library")} {
		if info, err := os.Stat(folder); err != nil || !info.IsDir() {
			t.Fatalf("first launch did not create %s: %v", folder, err)
		}
	}

	initial, err := os.ReadFile(filepath.Join(profilesDir, "Default.bssv"))
	if err != nil {
		t.Fatal(err)
	}
	var alternate savedConfig
	if err := json.Unmarshal(initial, &alternate); err != nil {
		t.Fatal(err)
	}
	alternate.Text = "Other profile"
	alternate.Blocks = []string{"clock", "latency", "text"}
	alternate.BuffPanel.Mode = "checklist"
	alternate.BuffPanel.Enabled = true
	alternate.BuffPanel.RedBoost = true
	alternate.BuffPanel.ShowStacks = true
	alternate.BuffPanel.BearMorph = true
	alternateData, err := json.Marshal(alternate)
	if err != nil {
		t.Fatal(err)
	}
	alternatePath := filepath.Join(profilesDir, "Other.bssv")
	if err := os.WriteFile(alternatePath, alternateData, 0600); err != nil {
		t.Fatal(err)
	}
	if err := session.LoadProfile("../Other.bssv"); err == nil {
		t.Fatalf("profile load ../Other.bssv: %v", err)
	}
	if err := session.LoadProfile("Other.bssv"); err != nil ||
		session.Watermark().Text != "Other profile" || strings.Join(session.Watermark().Blocks, ",") != "clock,text" {
		t.Fatalf("profile load Other.bssv: %v", err)
	}
	if panel := session.Watermark().BuffPanel; !panel.Enabled || !panel.RedBoost || !panel.Precision || !panel.ShowStacks || !panel.BearMorph || panel.Focus || panel.Stinger {
		t.Fatalf("old Checklist selection not preserved: %+v", panel)
	}
	if err := session.EditProfile("create", "Farm.bssv", ""); err != nil {
		t.Fatalf("profile create Farm.bssv: %v", err)
	}
	if err := session.EditProfile("create", "Farm.bssv", ""); err == nil {
		t.Fatalf("profile create Farm.bssv: %v", err)
	}
	if err := session.EditProfile("rename", "Farm.bssv", "Other.bssv"); err == nil {
		t.Fatalf("profile rename Farm.bssv: %v", err)
	}
	if err := session.EditProfile("rename", "Default.bssv", "Starter.bssv"); err != nil {
		t.Fatalf("profile rename Default.bssv: %v", err)
	}
	if err := session.EditProfile("save", "Starter.bssv", ""); err != nil {
		t.Fatalf("profile save Starter.bssv: %v", err)
	}
	renamed, err := os.ReadFile(filepath.Join(profilesDir, "Starter.bssv"))
	if err != nil || !strings.Contains(string(renamed), "Other profile") {
		t.Fatalf("saved profile has wrong data: %v", err)
	}
	if err := session.EditProfile("delete", "Starter.bssv", ""); err != nil {
		t.Fatalf("profile delete Starter.bssv: %v", err)
	}
	if !session.Watermark().Visible {
		t.Fatal("watermark must start enabled")
	}
	if _, err := session.UpdateHUD(HUDChange{}); err == nil {
		t.Fatalf("missing visible setting: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Visible: new(false)}); err != nil || session.Watermark().Visible {
		t.Fatalf("watermark not disabled: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Visible: new(true), Text: new("Flower run"), Top: new(int32(74))}); err != nil || !session.Watermark().Visible {
		t.Fatalf("watermark not restored: %v", err)
	}
	if settings := session.Watermark(); settings.Text != "Flower run" || settings.Top != 74 {
		t.Fatalf("editor settings not applied: %+v", settings)
	}
	if _, err := session.UpdateHUD(HUDChange{Top: new(int32(256))}); err == nil || session.Watermark().Top != 74 {
		t.Fatalf("invalid offset accepted: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Text: new(" ")}); err == nil || session.Watermark().Text != "Flower run" {
		t.Fatalf("empty text accepted: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Font: new("segoe"), Accent: new("mint")}); err != nil {
		t.Fatalf("appearance update failed: %v", err)
	}
	if settings := session.Watermark(); settings.Font != "segoe" || settings.Accent != "mint" || settings.Top != 74 {
		t.Fatalf("unexpected appearance: %+v", settings)
	}
	if _, err := session.UpdateHUD(HUDChange{Font: new("unknown"), Accent: new("lilac")}); err == nil || session.Watermark().Accent != "mint" {
		t.Fatalf("invalid appearance accepted: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Glow: new(true)}); err != nil || !session.Watermark().Glow {
		t.Fatalf("glow not enabled: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Glow: new(false)}); err != nil || session.Watermark().Glow {
		t.Fatalf("glow not disabled: %v", err)
	}
	blocks := []string{"clock", "image", "text", "session"}
	if state, err := session.UpdateHUD(HUDChange{Blocks: &blocks}); err != nil || !slices.Equal(state.Blocks, blocks) {
		t.Fatal("block order not applied", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Blocks: &[]string{"latency"}}); err == nil {
		t.Fatalf("removed latency block accepted: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Blocks: &[]string{"clock", "clock"}}); err == nil {
		t.Fatalf("duplicate block accepted: %v", err)
	}
	if err := session.PinImage("unknown"); err == nil || session.Watermark().Sticker != "" {
		t.Fatal("invalid image accepted")
	}
	if err := session.PinImage("Bee"); err != nil || session.Watermark().Sticker != "data:image/webp;base64,AA==" {
		t.Fatal("pin failed", err)
	}
	const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aP1sAAAAASUVORK5CYII="
	if err := session.UploadImage("Pixel.png", pixel); err != nil {
		t.Fatal(err)
	}
	if err := session.PinImage("custom-1"); err != nil {
		t.Fatal(err)
	}
	if err := session.DeleteImage("custom-1"); err != nil || len(session.LibrarySnapshot().Images) != 2 || strings.Contains(session.Watermark().Sticker, "image/png") {
		t.Fatal("delete failed", err)
	}
	if _, err := os.Stat(filepath.Join(configDir, "library", "custom-1.bin")); !os.IsNotExist(err) {
		t.Fatalf("removed image copy still present: %v", err)
	}
	const image = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aP1sAAAAASUVORK5CYII="
	if err := session.UploadImage("Kept.png", image); err != nil {
		t.Fatal(err)
	}
	if err := session.PinImage("custom-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := session.UpdateHUD(HUDChange{WatermarkPosition: &appearance.HUDPosition{Custom: true, X: 100, Y: 70}}); err == nil {
		t.Fatalf("protected HUD position accepted: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{WatermarkPosition: &appearance.HUDPosition{Custom: true, X: 1000, Y: 420}, BuffPosition: &appearance.HUDPosition{Custom: true, X: 1290, Y: 630}}); err != nil {
		t.Fatalf("custom HUD position rejected: %v", err)
	}

	if _, err := session.UpdateHUD(HUDChange{BuffPanel: &appearance.BuffPanelSettings{Enabled: true, ShowStacks: true, HideMaxStacks: true, Focus: true, Precision: true, Stinger: true, BearMorph: true}}); err != nil {
		t.Fatalf("White preset rejected: %v", err)
	}
	if err := session.EditProfile("save", "Farm.bssv", ""); err != nil {
		t.Fatalf("profile save Farm.bssv: %v", err)
	}
	if _, err := session.UpdateHUD(HUDChange{Visible: new(false), Glow: new(true), Bottom: new(true), Scale: new(117), BSSStyle: new(true)}); err != nil {
		t.Fatalf("save before restart: %v", err)
	}
	session.RequestExit()
	select {
	case <-session.Exit():
	case <-time.After(time.Second):
		t.Fatal("exit signal not delivered")
	}

	restarted := New(58, nil, builtins, configDir, nil)

	if state := restarted.Watermark(); !state.Visible || !state.Glow || state.Text != "Flower run" ||
		state.Font != "segoe" || state.Accent != "mint" || state.Top != 74 || !state.Bottom || !state.BSSStyle || !state.BuffPanel.Enabled || !state.BuffPanel.ShowStacks || !state.BuffPanel.HideMaxStacks || state.BuffPanel.RedBoost || !state.BuffPanel.Focus || !state.BuffPanel.Precision || !state.BuffPanel.Stinger || !state.BuffPanel.BearMorph || state.WatermarkPosition.X != 1000 || state.BuffPosition.Y != 630 || state.Scale != 117 || state.Sticker != image ||
		strings.Join(state.Blocks, ",") != "clock,image,text,session" {
		t.Fatalf("wrong state after restart: %+v", state)
	}
	session = restarted
	if _, err := session.UpdateHUD(HUDChange{BuffPanel: &appearance.BuffPanelSettings{Enabled: true, ShowStacks: false, HideMaxStacks: false, Focus: true, Precision: true, Stinger: false, BearMorph: false}}); err != nil || restarted.Watermark().BuffPanel.ShowStacks || restarted.Watermark().BuffPanel.HideMaxStacks || restarted.Watermark().BuffPanel.Stinger || restarted.Watermark().BuffPanel.BearMorph {
		t.Fatalf("could not disable stack display: %v", err)
	}
	if err := session.LoadProfile("Farm.bssv"); err != nil || !restarted.Watermark().BuffPanel.ShowStacks || !restarted.Watermark().BuffPanel.HideMaxStacks || !restarted.Watermark().BuffPanel.Stinger || !restarted.Watermark().BuffPanel.BearMorph {
		t.Fatalf("profile load Farm.bssv: %v", err)
	}
	profile, err := os.ReadFile(filepath.Join(configDir, "Current.bssv"))
	if err != nil || strings.Contains(string(profile), "data:image") || strings.Contains(string(profile), "visible") || strings.Contains(string(profile), "checklist") || !strings.Contains(string(profile), `"mode": "dynamic"`) {
		t.Fatalf("invalid file separation: %v", err)
	}
	if _, err := os.Stat(filepath.Join(profilesDir, "Default.bssv")); !os.IsNotExist(err) {
		t.Fatalf("default profile recreated after restart: %v", err)
	}
}
