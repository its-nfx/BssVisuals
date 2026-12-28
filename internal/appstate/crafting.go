package appstate

import (
	"context"
	"encoding/json"
	"fmt"

	"os"
	"path/filepath"
	"time"

	"bssvisuals/internal/crafting"
)

type InventoryScanner func(context.Context) (map[string]int64, error)

func (s *Session) SetInventoryScanner(scanner InventoryScanner) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inventoryScanner = scanner
}

// InventorySavedAt возвращает время сохранения библиотеки для Overview.
func (s *Session) InventorySavedAt() time.Time {
	if s.configDir != "" {
		if info, err := os.Stat(filepath.Join(s.configDir, "CraftingInventory.json")); err == nil && info.Mode().IsRegular() {
			return info.ModTime()
		}
	}
	return time.Time{}
}

func (s *Session) OpenScanLogs() error {
	if s == nil || s.configDir == "" || s.openFolder == nil {
		return fmt.Errorf("The scan logs folder is unavailable.")
	}
	folder := filepath.Join(s.configDir, "CraftingScanLogs")
	if err := os.MkdirAll(folder, 0700); err != nil || !s.openFolder(folder) {
		return fmt.Errorf("Could not open the scan logs folder.")
	}
	return nil
}

// ScanInventory сохраняет частичные результаты при отмене сканирования.
func (s *Session) ScanInventory(ctx context.Context) (map[string]int64, error) {
	s.mu.Lock()
	scan := s.inventoryScanner
	s.mu.Unlock()
	if scan == nil {
		return nil, fmt.Errorf("The Roblox inventory scanner is unavailable.")
	}
	if !s.inventoryScanMu.TryLock() {
		return nil, fmt.Errorf("An inventory scan is already running.")
	}
	defer s.inventoryScanMu.Unlock()
	return scan(ctx)
}

func (s *Session) Inventory() (map[string]int64, error) {
	if s == nil || s.configDir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "CraftingInventory.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	var inventory map[string]int64
	if err != nil || json.Unmarshal(data, &inventory) != nil || !validCraftingInventory(inventory) {
		return nil, fmt.Errorf("Could not read the saved inventory.")
	}
	return inventory, nil
}

func (s *Session) SaveInventory(inventory map[string]int64) error {
	if !validCraftingInventory(inventory) {
		return fmt.Errorf("Invalid inventory counts.")
	}
	if s == nil || s.configDir == "" {
		return fmt.Errorf("The inventory folder is unavailable.")
	}
	data, err := json.MarshalIndent(inventory, "", "  ")
	if err == nil {
		err = writeConfigFile(filepath.Join(s.configDir, "CraftingInventory.json"), data)
	}
	if err != nil {
		return fmt.Errorf("Could not save inventory counts: %w", err)
	}
	return nil
}

func validCraftingInventory(inventory map[string]int64) bool {
	if inventory == nil || len(inventory) > 256 {
		return false
	}
	recipes, err := crafting.Recipes()
	if err != nil {
		return false
	}
	materials := make(map[string]bool)
	for _, recipe := range recipes {
		for _, ingredient := range recipe.Ingredients {
			materials[ingredient.Item] = true
		}
	}
	for item, count := range inventory {
		if !materials[item] || count < 0 || count > 9_007_199_254_740_991 {
			return false
		}
	}
	return true
}
