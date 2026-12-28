package appstate

import (
	"bssvisuals/internal/appearance"
	"encoding/json"
	"os"
	"path/filepath"

	"testing"
)

func TestHUDScaleOpacity(t *testing.T) {
	configDir := t.TempDir()
	session := New(58, nil, nil, configDir, nil)

	if state := session.Watermark(); state.Opacity != 100 || state.BuffScale != 100 || state.BuffOpacity != 100 {
		t.Fatalf("default size and opacity: %+v", state)
	}
	if appearance.BuffPanelWidth != 172 || appearance.BuffRowHeight != 30 || appearance.BuffPanelBaseScale != 110 {
		t.Fatal("unexpected preview geometry")
	}
	for _, change := range []HUDChange{{Opacity: new(101)}, {BuffOpacity: new(-1)}, {BuffScale: new(74)}, {BuffScale: new(151)}} {
		if _, err := session.UpdateHUD(change); err == nil {
			t.Fatalf("invalid settings accepted: %+v", change)
		}
	}
	if _, err := session.UpdateHUD(HUDChange{Opacity: new(0), BuffScale: new(137), BuffOpacity: new(45), WatermarkPosition: &appearance.HUDPosition{Custom: true, X: 834, Y: 150, CenterX: true}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(configDir, "Current.bssv"))
	if err != nil {
		t.Fatal(err)
	}
	var persisted map[string]any
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted["opacity"] != float64(0) || persisted["buffScale"] != float64(137) || persisted["buffOpacity"] != float64(45) {
		t.Fatalf("size and opacity not saved: %s", data)
	}

	session = New(58, nil, nil, configDir, nil)

	if state := session.Watermark(); state.Opacity != 0 || state.BuffScale != 137 || state.BuffOpacity != 45 || !state.WatermarkPosition.CenterX {
		t.Fatalf("size and opacity not restored: %+v", state)
	}

	delete(persisted, "opacity")
	delete(persisted, "buffScale")
	delete(persisted, "buffOpacity")
	legacyData, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	oldConfig, err := decodeConfig(legacyData)
	if err != nil {
		t.Fatal(err)
	}
	if oldConfig.Opacity != 100 || oldConfig.BuffScale != 100 || oldConfig.BuffOpacity != 100 {
		t.Fatalf("legacy config migration: %+v", oldConfig)
	}
	persisted["blocks"] = []string{"latency"}
	legacyData, err = json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	oldConfig, err = decodeConfig(legacyData)
	if err != nil || oldConfig.Blocks == nil || len(oldConfig.Blocks) != 0 {
		t.Fatalf("legacy profile with only removed block: blocks=%v err=%v", oldConfig.Blocks, err)
	}
	// До появления BuffPanel режим усилений хранился отдельным флагом.
	persisted["buffPanel"] = map[string]any{"mode": ""}
	persisted["boostMode"] = true
	legacyData, err = json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	oldConfig, err = decodeConfig(legacyData)
	if err != nil || oldConfig.BuffPanel.Mode != "dynamic" || !oldConfig.BuffPanel.Enabled ||
		!oldConfig.BuffPanel.RedBoost || !oldConfig.BuffPanel.Focus || !oldConfig.BuffPanel.Precision || oldConfig.BoostMode {
		t.Fatalf("legacy boost mode migration: %+v err=%v", oldConfig, err)
	}

}
