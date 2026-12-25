package nativeui

import (
	"image"
	"testing"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/webui"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestGeneralSettings(t *testing.T) {
	dir := t.TempDir()
	settings, err := webui.Start("", nil, 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer settings.Close()
	s := newShell(nil)
	s.watermarkUI.connection = WatermarkConnection{Read: settings.Watermark, URL: settings.URL()}
	s.openFeature(1, "visuals/general")
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Now: time.Unix(100, 0),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1040, 620)),
	}
	frame := func() {
		ops.Reset()
		s.update(gtx)
		s.layout(gtx)
	}
	e := &s.miscUI
	frame()
	if e.font.open || e.hud.open || e.accent.open {
		t.Fatal("dropdowns must start closed")
	}
	if e.font.value != appearance.FontInter {
		t.Fatalf("initial font = %q, want inter", e.font.value)
	}
	choose := func(dropdown *generalDropdown, index int) {
		t.Helper()
		if !dropdown.open {
			dropdown.trigger.Click()
			frame()
		}
		if !dropdown.open {
			return
		}
		dropdown.options[index].click.Click()
		frame()
	}
	choose(&e.font, 1)
	if got := settings.Watermark().Font; got != "roboto" {
		t.Fatalf("font after selection = %q, want roboto", got)
	}
	if e.font.open {
		t.Fatal("font dropdown stayed open after selection")
	}
	choose(&e.hud, 1)
	if got := settings.Watermark(); !got.BSSStyle {
		t.Fatalf("BSS style after selection = %v, want true", got.BSSStyle)
	}
	if !e.accent.disabled {
		t.Fatal("accent dropdown must be disabled in BSS Style")
	}
	choose(&e.accent, 1)
	before := settings.Watermark().Accent
	if got := settings.Watermark().Accent; got != before || e.accent.value == appearance.AccentMint {
		t.Fatalf("accent changed while BSS Style enabled: %q", got)
	}
	choose(&e.hud, 0)
	if settings.Watermark().BSSStyle {
		t.Fatal("BSS style was not disabled")
	}
	choose(&e.accent, 1)
	if got := settings.Watermark().Accent; got != appearance.AccentMint {
		t.Fatalf("accent after selection = %q, want mint", got)
	}
	if e.accent.value != appearance.AccentMint || e.font.value != "roboto" || e.hud.value != "color" {
		t.Fatalf("dropdown labels = font %q hud %q accent %q", e.font.value, e.hud.value, e.accent.value)
	}

	settings.Close()
	reopened, err := webui.Start("", nil, 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got := reopened.Watermark()
	if got.Font != "roboto" || got.BSSStyle || got.Accent != appearance.AccentMint {
		t.Fatalf("reopened general settings = %+v", got)
	}
}

func TestGeneralPageLayout(t *testing.T) {
	s := newShell(nil)
	s.openFeature(1, "visuals/general")
	for _, size := range []image.Point{{X: 900, Y: 480}, {X: 1280, Y: 860}} {
		var ops op.Ops
		gtx := layout.Context{
			Ops: &ops, Now: time.Unix(100, 0),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size),
		}
		s.update(gtx)
		if got := s.layout(gtx).Size; got != size {
			t.Fatalf("Misc window %v = %v", size, got)
		}
	}
}
