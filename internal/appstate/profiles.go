package appstate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

func configError(err error) error { return fmt.Errorf("Could not save settings: %w", err) }

type ProfileInfo struct {
	Name     string `json:"name"`
	Modified int64  `json:"modified"`
	Size     int64  `json:"size"`
	Active   bool   `json:"active"`
}

func (s *Session) Profiles() ([]ProfileInfo, error) {

	if s == nil || s.configDir == "" {
		return nil, fmt.Errorf("Profiles folder is unavailable.")
	}
	files, err := os.ReadDir(s.profilesDir())
	if err != nil {
		return nil, fmt.Errorf("Could not read the profiles folder.")
	}
	s.mu.Lock()
	active := s.activeProfile
	s.mu.Unlock()
	infos := []ProfileInfo{}
	for _, file := range files {
		if !file.Type().IsRegular() || !validProfileName(file.Name()) {
			continue
		}
		info, err := file.Info()
		if err != nil {
			continue
		}
		infos = append(infos, ProfileInfo{
			Name: file.Name(), Modified: info.ModTime().UnixMilli(), Size: info.Size(),
			Active: strings.EqualFold(file.Name(), active),
		})
	}
	slices.SortFunc(infos, func(a, b ProfileInfo) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		if a.Modified != b.Modified {
			if a.Modified > b.Modified {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return infos, nil
}
func (s *Session) ExportProfile(name string) ([]byte, error) {
	if s.configDir == "" {
		return nil, fmt.Errorf("Profiles folder is unavailable.")
	}
	path := s.currentPath()
	if name != "" {
		if !validProfileName(name) {
			return nil, fmt.Errorf("Choose a valid BSSF profile name.")
		}
		path = filepath.Join(s.profilesDir(), name)
	}
	s.mu.Lock()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		s.mu.Unlock()
		return nil, fmt.Errorf("Profile file is missing or invalid.")
	}
	data, err := os.ReadFile(path)
	s.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("Could not read the profile.")
	}
	return data, nil
}
func (s *Session) ImportProfile(name string, data []byte) error {
	legacy := strings.EqualFold(filepath.Ext(name), legacyExtension)
	name = upgradeProfileName(name)
	if s == nil || s.configDir == "" {
		return fmt.Errorf("Profiles folder is unavailable.")
	}
	if !validProfileName(name) {
		return fmt.Errorf("Choose a valid BSSF profile name.")
	}
	if len(data) > 64<<10 {
		return fmt.Errorf("Profile file is missing or invalid.")
	}
	if legacy {
		data = upgradeLegacySettings(data)
	}
	if _, err := decodeConfig(data); err != nil {
		return fmt.Errorf("This file is not a supported BssFlow profile.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.profilesDir(), name)
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("A profile with this name already exists.")
	} else if !os.IsNotExist(err) {
		return configError(err)
	}
	if err := writeConfigFile(path, data); err != nil {
		return configError(err)
	}
	return nil
}
func (s *Session) LoadProfile(name string) error {
	if s == nil || s.configDir == "" {
		return fmt.Errorf("Profiles folder is unavailable.")
	}
	if !validProfileName(name) {
		return fmt.Errorf("Choose a valid BSSF profile name.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.profilesDir(), name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return fmt.Errorf("Profile file is missing or invalid.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Could not read the profile.")
	}
	config, err := decodeConfig(data)
	if err != nil {
		return fmt.Errorf("This file is not a supported BssFlow profile.")
	}
	previous, previousPin, previousProfile := s.watermark, s.pinnedImage, s.activeProfile
	s.applyAppearance(config)
	s.pinnedImage = config.Pinned
	s.chooseSticker()
	s.activeProfile = name
	if err := s.saveConfig(); err != nil {
		s.watermark, s.pinnedImage, s.activeProfile = previous, previousPin, previousProfile
		return configError(err)
	}
	s.notifyHUD()
	return nil
}
func (s *Session) EditProfile(action, name, newName string) error {
	if s == nil || s.configDir == "" {
		return fmt.Errorf("Profiles folder is unavailable.")
	}
	if !validProfileName(name) {
		return fmt.Errorf("Choose a valid BSSF profile name.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.profilesDir(), name)
	info, err := os.Lstat(path)
	if action == "create" {
		if err == nil {
			return fmt.Errorf("A profile with this name already exists.")
		}
		if !os.IsNotExist(err) {
			return configError(err)
		}
	} else if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("Profile file is missing or invalid.")
	}
	switch action {
	case "create":
		err = writeProfile(path, s.defaults)
	case "save":
		err = s.saveProfile(path)
	case "delete":
		err = os.Remove(path)
	case "rename":
		if !validProfileName(newName) {
			return fmt.Errorf("Choose a valid profile name.")
		}
		destination := filepath.Join(s.profilesDir(), newName)
		target, statErr := os.Lstat(destination)
		if statErr == nil && !(strings.EqualFold(path, destination) && os.SameFile(info, target)) {
			return fmt.Errorf("A profile with this name already exists.")
		}
		if statErr != nil && !os.IsNotExist(statErr) {
			return configError(statErr)
		}
		err = os.Rename(path, destination)
	default:
		return fmt.Errorf("Unknown profile action.")
	}
	if err != nil {
		return configError(err)
	}
	previousProfile := s.activeProfile
	switch action {
	case "save":
		s.activeProfile = name
	case "delete":
		if strings.EqualFold(s.activeProfile, name) {
			s.activeProfile = ""
		}
	case "rename":
		if strings.EqualFold(s.activeProfile, name) {
			s.activeProfile = newName
		}
	}
	if previousProfile != s.activeProfile {
		if err := s.saveConfig(); err != nil {
			return configError(err)
		}
	}
	return nil
}
func validProfileName(name string) bool {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if !strings.EqualFold(ext, profileExtension) || base == "" || len(name) > 120 ||
		strings.TrimSpace(base) != base || strings.HasPrefix(base, ".") || strings.HasSuffix(base, ".") ||
		strings.ContainsAny(base, `<>:"/\|?*`) || strings.IndexFunc(base, unicode.IsControl) >= 0 {
		return false
	}
	reserved, _, _ := strings.Cut(strings.ToUpper(base), ".")
	switch reserved {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	return !(len(reserved) == 4 && (strings.HasPrefix(reserved, "COM") || strings.HasPrefix(reserved, "LPT")) &&
		reserved[3] >= '0' && reserved[3] <= '9')
}
