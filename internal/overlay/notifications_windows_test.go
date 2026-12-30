//go:build windows

package overlay

import (
	"bssflow/internal/appearance"
	"testing"
	"time"
)

func TestNotificationThresholds(t *testing.T) {
	n := appearance.DefaultNotifications()
	n.Enabled = true
	state := appearance.Watermark{Notifications: n}
	p := monitoredPanel(state)
	if !p.Enabled || !p.Precision || !p.Focus || !p.RedBoost || !p.ScorchingStar {
		t.Fatal(p)
	}
	timers := [maxBuffRows]int{6, 6, 6}
	timers[scorchingIndex] = 5
	if visibleBuffRows(state.BuffPanel, timers) != ([maxBuffRows]bool{}) {
		t.Fatal("panel leaked")
	}
	var l notificationLayer
	now := time.Now()
	check := func(left, count int) {
		t.Helper()
		now = now.Add(200 * time.Millisecond)
		if got := l.events(n, timers, left, now); len(got) != count {
			t.Fatal(got)
		}
	}
	check(0, 0)
	timers[0], timers[1], timers[2] = 5, 4, 5
	check(6, 3)
	check(5, 1)
	check(4, 0)
	timers[0] = 0
	check(0, 0)
	timers[0] = 4
	check(3, 0)
	timers[0] = 15
	check(30, 0)
	timers[0] = 5
	check(4, 2)
}
