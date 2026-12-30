package nativeui

import (
	"bssflow/internal/appearance"
	"bssflow/internal/appstate"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"testing"
	"time"
)

func TestNotificationsProfile(t *testing.T) {
	settings := appstate.New(100, nil, nil, t.TempDir(), nil)
	s := newShell(nil)
	s.watermarkUI.connection = settings
	s.openFeature(1, "visuals/notifications")
	var ops op.Ops
	g := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1040, 620))}
	frame := func() { ops.Reset(); s.update(g); s.layout(g) }
	frame()
	e := &s.notices
	if e.state != appearance.DefaultNotifications() {
		t.Fatal(e.state)
	}
	e.switches[0].Click()
	e.switches[1].Click()
	e.steps[1].Click()
	e.steps[2].Click()
	e.test.Click()
	frame()
	if e.until.Sub(g.Now) != 3*time.Second {
		t.Fatal("test duration")
	}
	s.openFeature(1, "visuals/hud")
	frame()
	s.hudUI.noticeTab.Click()
	frame()
	if s.hudUI.selected != hudOverlayNotice {
		t.Fatal("selector")
	}
	if s.saveHUDPosition(hudOverlayNotice, hudPoint{X: 400, Y: 60}) {
		t.Fatal("protected area")
	}
	s.hudUI.noticeX.SetText("510")
	s.hudUI.noticeY.SetText("321")
	s.commitHUDCoordinates(hudOverlayNotice, s.hudUI.fields())
	hudSliderSet(&s.hudUI.noticeScale.value, 125, hudScaleMin, hudScaleMax)
	hudSliderSet(&s.hudUI.noticeOpacity.value, 70, hudOpacityMin, hudOpacityMax)
	s.hudUI.noticeScale.dirty = true
	s.hudUI.noticeOpacity.dirty = true
	frame()
	n := settings.Watermark().Notifications
	if !n.Enabled || n.Sound || n.Seconds != 6 || n.Tokens != 4 || n.Position.X != 510 || n.Position.Y != 321 || n.Scale != 125 || n.Opacity != 70 {
		t.Fatal(n)
	}
	if err := settings.EditProfile("create", "Alerts.bssf", ""); err != nil {
		t.Fatal(err)
	}
	if err := settings.EditProfile("save", "Alerts.bssf", ""); err != nil {
		t.Fatal(err)
	}
	defaults := appearance.DefaultNotifications()
	if _, err := settings.UpdateHUD(appstate.HUDChange{Notifications: &defaults}); err != nil {
		t.Fatal(err)
	}
	if err := settings.LoadProfile("Alerts.bssf"); err != nil {
		t.Fatal(err)
	}
	if settings.Watermark().Notifications != n {
		t.Fatal("profile mismatch")
	}
	size := s.hudUI.sizeFor(hudOverlayNotice)
	if size.W != 320 || size.H != 225 {
		t.Fatal(size)
	}
}
