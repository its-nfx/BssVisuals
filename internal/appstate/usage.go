package appstate

import (
	"encoding/json"
	"fmt"

	"maps"

	"os"
	"path/filepath"
)

func validUsageFeature(feature string) bool {
	switch feature {
	case "visuals/watermark", "visuals/buffs", "visuals/hud", "tools/crafting", "visuals/general", "config":
		return true
	default:
		return false
	}
}

func (s *Session) loadUsage() {
	s.usage = make(map[string]uint64)
	if s.configDir == "" {
		return
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "Usage.json"))
	if os.IsNotExist(err) {
		return
	}
	var saved map[string]uint64
	if err != nil || json.Unmarshal(data, &saved) != nil {
		fmt.Println("  [appstate] could not read feature usage")
		return
	}
	for feature, count := range saved {
		if validUsageFeature(feature) {
			s.usage[feature] = count
		}
	}
}

// UsageCounts возвращает снимок локальных счётчиков для Overview.
func (s *Session) UsageCounts() map[string]uint64 {
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	return maps.Clone(s.usage)
}

// RecordFeatureUse записывает только количество открытий известных функций.
func (s *Session) RecordFeatureUse(feature string) error {
	if !validUsageFeature(feature) {
		return fmt.Errorf("unknown feature")
	}
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	if s.usage[feature] < ^uint64(0) {
		s.usage[feature]++
	}
	if s.configDir == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.usage, "", "  ")
	if err != nil {
		return err
	}
	return writeConfigFile(filepath.Join(s.configDir, "Usage.json"), data)
}
