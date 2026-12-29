package appstate

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"bssflow/internal/appearance"
)

const legacyExtension = ".bssv"

func upgradeProfileName(name string) string {
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, legacyExtension) {
		return strings.TrimSuffix(name, ext) + profileExtension
	}
	return name
}

// Меняем только старое имя приложения и ссылку на профиль.
// Пользовательский текст и неизвестные поля оставляем на месте.
func upgradeLegacySettings(data []byte) []byte {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return data
	}
	changed := false
	for _, key := range []string{"text", "activeProfile"} {
		var value string
		if json.Unmarshal(fields[key], &value) != nil {
			continue
		}
		replacement := value
		if key == "activeProfile" {
			replacement = upgradeProfileName(value)
		} else if value == "Bss Visuals" || value == "BSS Visuals" || value == "BssVisuals" {
			replacement = appearance.WatermarkText
		}
		if replacement != value {
			fields[key], _ = json.Marshal(replacement)
			changed = true
		}
	}
	if !changed {
		return data
	}
	updated, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return data
	}
	return updated
}

// PrepareUserConfigDir публикует копию только после успешного переноса.
// Существующий BssFlow имеет приоритет, старый каталог остаётся нетронутым.
func PrepareUserConfigDir(parent string) (string, error) {
	dir := filepath.Join(parent, "BssFlow")
	legacy := filepath.Join(parent, "BssVisuals")
	if _, err := os.Lstat(dir); err == nil {
		return dir, PrepareConfigDir(dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	info, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
		return dir, PrepareConfigDir(dir)
	}
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".bssflow-migration-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := PrepareConfigDir(stage); err != nil {
		return "", err
	}
	if err := copyLegacyData(legacy, stage); err != nil {
		return "", err
	}
	if err := os.Rename(stage, dir); err != nil {
		return "", err
	}
	return dir, nil
}

func copyLegacyData(source, dest string) error {
	// Берём только данные приложения. Не заходим в журналы сканера и по ссылкам.
	return fs.WalkDir(os.DirFS(source), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == "." || path == "Profiles" || path == "library" {
				return nil
			}
			return fs.SkipDir
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		name := entry.Name()
		target := path
		config := false
		switch {
		case path == "Usage.json" || path == "CraftingInventory.json":
		case path == "Current.bssv" || path == "Current.json":
			if path == "Current.json" {
				if _, err := os.Lstat(filepath.Join(source, "Current.bssv")); err == nil {
					return nil
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			config = true
			target = upgradeProfileName(path)
		case strings.HasPrefix(path, "Profiles/") && (strings.EqualFold(filepath.Ext(name), legacyExtension) || strings.EqualFold(filepath.Ext(name), ".json")):
			config = true
			target = upgradeProfileName(path)
		case strings.HasPrefix(path, "library/") && (name == "index.json" || strings.HasSuffix(name, ".bin")):
		default:
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(source, path))
		if err != nil {
			return err
		}
		if config {
			data = upgradeLegacySettings(data)
		}
		file := filepath.Join(dest, target)
		if err := os.WriteFile(file, data, 0600); err != nil {
			return err
		}
		return os.Chtimes(file, info.ModTime(), info.ModTime())
	})
}
