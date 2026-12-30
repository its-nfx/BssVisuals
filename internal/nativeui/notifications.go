package nativeui

import (
	"bssflow/internal/appearance"
	"bssflow/internal/appstate"
	"fmt"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"time"
)

type notificationEditor struct {
	state        appearance.Notifications
	switches     [6]widget.Clickable
	motions      [6]tween
	steps        [4]widget.Clickable
	positions    [6]widget.Clickable
	test, expand widget.Clickable
	collapsed    bool
	preview      widget.Image
	until        time.Time
	status       string
}

var noticePositions = [...]struct {
	name string
	pos  appearance.HUDPosition
}{
	{"Top left", appearance.HUDPosition{Custom: true, X: 348, Y: 120}},
	{"Top center", appearance.HUDPosition{Custom: true, CenterX: true, X: 832, Y: 120}},
	{"Top right", appearance.HUDPosition{}},
	{"Bottom left", appearance.HUDPosition{Custom: true, X: 348, Y: 884}},
	{"Bottom center", appearance.HUDPosition{Custom: true, CenterX: true, X: 832, Y: 740}},
	{"Bottom right", appearance.HUDPosition{Custom: true, X: 1648, Y: 884}},
}

func (s *shell) updateNotifications(gtx layout.Context, hud bool) {
	e := &s.notices
	c := s.watermarkUI.connection
	if c == nil {
		return
	}
	e.state = c.Watermark().Notifications
	n := e.state
	if hud {
		for i, v := range noticePositions {
			if e.positions[i].Clicked(gtx) {
				n.Position = v.pos
			}
		}
	} else {
		for i, p := range []*bool{&n.Enabled, &n.Sound, &n.Precision, &n.RedBoost, &n.Focus, &n.ScorchingStar} {
			if e.switches[i].Clicked(gtx) {
				*p = !*p
			}
		}
		if e.expand.Clicked(gtx) {
			e.collapsed = !e.collapsed
		}
		for i, p := range []*int{&n.Seconds, &n.Tokens} {
			if e.steps[i*2].Clicked(gtx) {
				*p--
			}
			if e.steps[i*2+1].Clicked(gtx) {
				*p++
			}
		}
		if e.test.Clicked(gtx) {
			img := appearance.NoticeImage([]appearance.Notice{{Title: "Precision", Detail: fmt.Sprintf("Expires in %ds", n.Seconds)}})
			e.preview = widget.Image{Src: paint.NewImageOp(img), Fit: widget.Contain}
			e.until = gtx.Now.Add(appearance.NoticeDuration)
			if n.Sound {
				playNotification()
			}
		}
	}
	if n != e.state {
		_, err := c.UpdateHUD(appstate.HUDChange{Notifications: &n})
		if err != nil {
			e.status = err.Error()
			return
		}
		e.status = ""
		e.state = n
	}
}

func (s *shell) notificationPosition(gtx layout.Context) layout.Dimensions {
	e := &s.notices
	return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(g layout.Context) layout.Dimensions {
			return s.label(g, "Notifications", 14, font.Bold, black.text)
		})}
		for i, v := range noticePositions {
			children = append(children, layout.Flexed(1, func(g layout.Context) layout.Dimensions {
				label := v.name
				if e.state.Position == v.pos {
					label = "✓ " + label
				}
				return s.watermarkButton(g, &e.positions[i], label, true)
			}))
		}
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(5)}.Layout(gtx, children...)
	})
}

func (s *shell) notificationsPage(gtx layout.Context, interactive bool) layout.Dimensions {
	if !interactive {
		gtx = gtx.Disabled()
	}
	e := &s.notices
	n := e.state
	toggle := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(g layout.Context) layout.Dimensions {
			return s.watermarkToggle(g, label, on, &e.switches[i], &e.motions[i])
		})
	}
	step := func(i, value, limit int, unit string) layout.FlexChild {
		return layout.Rigid(func(g layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(6)}.Layout(g,
				layout.Flexed(1, func(g layout.Context) layout.Dimensions {
					return s.label(g, fmt.Sprintf("Warn at %d %s left", value, unit), 13, font.Medium, black.text)
				}),
				layout.Rigid(func(g layout.Context) layout.Dimensions { return s.watermarkButton(g, &e.steps[2*i], "-", value > 1) }),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					return s.watermarkButton(g, &e.steps[2*i+1], "+", value < limit)
				}))
		})
	}
	card := func(rows ...layout.FlexChild) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			return s.panel(g, func(g layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(14)}.Layout(g, rows...)
			})
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(14)}.Layout(gtx,
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return s.label(g, "Notifications", 24, font.Bold, black.text)
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return watermarkColumns(g, card(toggle(0, "Enable notifications", n.Enabled), toggle(1, "Sound", n.Sound),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					return s.label(g, "Works even with Buff Panel off. Change position in HUD Editor.", 13, font.Normal, black.muted)
				}),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					return s.watermarkButton(g, &e.test, "Test notification", true)
				}),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					if !g.Now.Before(e.until) {
						return layout.Dimensions{}
					}
					g.Execute(op.InvalidateCmd{At: e.until})
					g.Constraints.Min.X = 0
					return e.preview.Layout(g)
				})), func(g layout.Context) layout.Dimensions {
				rows := []layout.FlexChild{layout.Rigid(func(g layout.Context) layout.Dimensions {
					label := "Buff expiry   −"
					if e.collapsed {
						label = "Buff expiry   +"
					}
					return s.watermarkButton(g, &e.expand, label, true)
				})}
				if !e.collapsed {
					rows = append(rows, step(0, n.Seconds, 15, "sec"), toggle(2, "Precision", n.Precision), toggle(3, "Red Boost", n.RedBoost), toggle(4, "Focus", n.Focus))
				}
				return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(12)}.Layout(g, layout.Rigid(card(rows...)), layout.Rigid(card(toggle(5, "Scorching Star", n.ScorchingStar), step(1, n.Tokens, 30, "tokens"))))
			})
		}), layout.Rigid(func(g layout.Context) layout.Dimensions { return s.label(g, e.status, 12, font.Normal, black.muted) }))
}
