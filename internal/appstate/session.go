package appstate

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"bssflow/internal/appearance"
)

func (s *Session) notifyHUD() {
	select {
	case s.updates <- struct{}{}:
	default:
	}
}

type Session struct {
	defaults         savedConfig
	updates          chan<- struct{}
	mu               sync.Mutex
	watermark        appearance.Watermark
	exit             chan struct{}
	once             sync.Once
	images           []LibraryImage
	pinnedImage      string
	activeProfile    string
	autoSyncOff      bool
	defaultSticker   string
	nextImageID      int
	configDir        string
	openFolder       func(string) bool
	inventoryScanner InventoryScanner
	inventoryScanMu  sync.Mutex
	usageMu          sync.Mutex
	usage            map[string]uint64
}

// Auto Sync общий для всех профилей. Для старых настроек он включён.
func (s *Session) AutoSync() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.autoSyncOff
}

func (s *Session) SetAutoSync(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.autoSyncOff
	s.autoSyncOff = !enabled
	if err := s.saveConfig(); err != nil {
		s.autoSyncOff = previous
		return err
	}
	return nil
}

// New загружает локальные настройки и библиотеку без сетевого сервера.
func New(top int32, updates chan<- struct{}, builtins map[string]string, configDir string, openFolder func(string) bool) *Session {
	s := &Session{
		exit:      make(chan struct{}),
		configDir: configDir,
		watermark: appearance.Watermark{
			Visible: true, Text: appearance.WatermarkText, Top: top, Scale: 100,
			Notifications: appearance.DefaultNotifications(), BuffPanel: appearance.BuffPanelSettings{Precision: true},
			Opacity: 100, BuffScale: 100, BuffOpacity: 100,
			Font: appearance.FontInter, Accent: appearance.AccentHoney,
			Blocks: appearance.DefaultBlocks(), Started: time.Now().UnixMilli(),
		},
	}

	// Снимаем заводские настройки до загрузки Current.bssf и библиотеки.
	defaults := s.snapshotConfig()
	defaults.Blocks = appearance.DefaultBlocks()
	if builtins["Photon Bee"] != "" {
		defaults.Pinned = "Photon Bee"
	}
	s.initLibrary(builtins)
	s.defaults = defaults
	s.updates = updates
	s.openFolder = openFolder
	s.loadUsage()
	return s
}

func validWatermarkText(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 32 &&
		strings.IndexFunc(text, unicode.IsControl) == -1
}

func validAccent(accent string) bool {
	switch accent {
	case appearance.AccentHoney, appearance.AccentMint, appearance.AccentLilac,
		appearance.AccentSky, appearance.AccentRose, appearance.AccentPeach:
		return true
	default:
		return false
	}
}

func validBlocks(blocks []string) bool {
	seen := map[string]bool{}
	for _, kind := range blocks {
		switch kind {
		case "image", "text", "clock", "session":
			if !seen[kind] {
				seen[kind] = true
				continue
			}
		}
		return false
	}
	return true
}

func (s *Session) Watermark() appearance.Watermark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.watermark
}

func (s *Session) SetSessionStarted(started int64) {
	s.mu.Lock()
	s.watermark.Started = started
	s.mu.Unlock()
}

func (s *Session) RequestExit() { s.once.Do(func() { close(s.exit) }) }

func (s *Session) Exit() <-chan struct{} { return s.exit }

// HUDChange меняет только переданные поля. Видимость относится к текущему сеансу.
type HUDChange struct {
	Notifications     *appearance.Notifications
	BuffPanel         *appearance.BuffPanelSettings
	WatermarkPosition *appearance.HUDPosition
	BuffPosition      *appearance.HUDPosition
	Visible           *bool
	Text              *string
	Top               *int32
	Bottom            *bool
	Scale             *int
	Opacity           *int
	BuffScale         *int
	BuffOpacity       *int
	Font              *string
	BSSStyle          *bool
	Accent            *string
	Glow              *bool
	Blocks            *[]string
}

func (s *Session) UpdateHUD(change HUDChange) (appearance.Watermark, error) {
	if s == nil {
		return appearance.Watermark{}, fmt.Errorf("Settings are unavailable")
	}
	if change == (HUDChange{}) {
		return appearance.Watermark{}, fmt.Errorf("Invalid watermark setting")
	}
	if change.Notifications != nil && !change.Notifications.Valid() {
		return appearance.Watermark{}, fmt.Errorf("Invalid notification settings")
	}
	if change.Text != nil {
		text := strings.TrimSpace(*change.Text)
		if !validWatermarkText(text) {
			return appearance.Watermark{}, fmt.Errorf("Use 1–32 characters for the watermark text")
		}
		change.Text = &text
	}
	if change.Top != nil && (*change.Top < 0 || *change.Top > 240) {
		return appearance.Watermark{}, fmt.Errorf("Use a top offset between 0 and 240 px")
	}
	if change.Scale != nil && !appearance.ValidWatermarkScale(*change.Scale) {
		return appearance.Watermark{}, fmt.Errorf("Unknown watermark scale")
	}
	if change.BuffScale != nil && !appearance.ValidWatermarkScale(*change.BuffScale) {
		return appearance.Watermark{}, fmt.Errorf("Unknown buff panel scale")
	}
	if (change.Opacity != nil && !appearance.ValidOpacity(*change.Opacity)) || (change.BuffOpacity != nil && !appearance.ValidOpacity(*change.BuffOpacity)) {
		return appearance.Watermark{}, fmt.Errorf("Use opacity between 0 and 100 percent")
	}
	if change.Font != nil {
		if !appearance.ValidFont(*change.Font) {
			return appearance.Watermark{}, fmt.Errorf("Unknown font")
		}
	}
	if change.Accent != nil && !validAccent(*change.Accent) {
		return appearance.Watermark{}, fmt.Errorf("Unknown accent")
	}
	if change.Blocks != nil && !validBlocks(*change.Blocks) {
		return appearance.Watermark{}, fmt.Errorf("Choose each supported block at most once")
	}
	for _, position := range []*appearance.HUDPosition{change.WatermarkPosition, change.BuffPosition} {
		if position != nil && !position.Valid() {
			return appearance.Watermark{}, fmt.Errorf("Place the HUD outside the protected zones.")
		}
	}
	s.mu.Lock()
	previous := s.watermark
	if change.Notifications != nil {
		s.watermark.Notifications = *change.Notifications
	}
	if change.BuffPanel != nil {
		s.watermark.BuffPanel = *change.BuffPanel
	}
	if change.WatermarkPosition != nil {
		s.watermark.WatermarkPosition = *change.WatermarkPosition
	}
	if change.BuffPosition != nil {
		s.watermark.BuffPosition = *change.BuffPosition
	}
	if change.Visible != nil {
		s.watermark.Visible = *change.Visible
	}
	if change.Text != nil {
		s.watermark.Text = *change.Text
	}
	if change.Top != nil {
		s.watermark.Top = *change.Top
	}
	if change.Bottom != nil {
		s.watermark.Bottom = *change.Bottom
	}
	if change.Scale != nil {
		s.watermark.Scale = *change.Scale
	}
	if change.Opacity != nil {
		s.watermark.Opacity = *change.Opacity
	}
	if change.BuffScale != nil {
		s.watermark.BuffScale = *change.BuffScale
	}
	if change.BuffOpacity != nil {
		s.watermark.BuffOpacity = *change.BuffOpacity
	}
	if change.Font != nil {
		s.watermark.Font = *change.Font
	}
	if change.BSSStyle != nil {
		s.watermark.BSSStyle = *change.BSSStyle
	}
	if change.Accent != nil {
		s.watermark.Accent = *change.Accent
	}
	if change.Glow != nil {
		s.watermark.Glow = *change.Glow
	}
	if change.Blocks != nil {
		s.watermark.Blocks = slices.Clone(*change.Blocks)
	}
	if (HUDChange{Visible: change.Visible}) != change {
		if err := s.saveConfig(); err != nil {
			s.watermark = previous
			s.mu.Unlock()
			return appearance.Watermark{}, configError(err)
		}
	}
	state := s.watermark
	s.mu.Unlock()
	s.notifyHUD()
	return state, nil
}
