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
	"image"
	"time"
)

type notificationEditor struct {
	state                         appearance.Notifications
	switches                      [6]widget.Clickable
	motions                       [6]tween
	steps                         [4]widget.Clickable
	previewSeconds, previewTokens int
	previewStar                   bool
	test, expand                  widget.Clickable
	collapsed                     bool
	preview                       widget.Image
	until                         time.Time
	status                        string
}

func (s *shell) updateNotifications(gtx layout.Context) {
	e := &s.notices
	c := s.watermarkUI.connection
	if c == nil {
		return
	}
	e.state = c.Watermark().Notifications
	n := e.state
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
		e.until = gtx.Now.Add(appearance.NoticeDuration)
		if n.Sound {
			playNotification()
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

func (s *shell) notificationsPage(gtx layout.Context, interactive bool) layout.Dimensions {
	if !interactive {
		gtx = gtx.Disabled()
	}
	e := &s.notices
	n := e.state
	toggle := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(g layout.Context) layout.Dimensions {
			control := func(g layout.Context) layout.Dimensions {
				return s.watermarkToggle(g, label, on, &e.switches[i], &e.motions[i])
			}
			if i < 2 {
				return control(g)
			}
			return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(10)}.Layout(g, layout.Rigid(func(g layout.Context) layout.Dimensions {
				return s.buffIcon(g, []int{2, 0, 1, appearance.ScorchingIcon}[i-2], 18)
			}), layout.Flexed(1, control))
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

	testing := gtx.Now.Before(e.until)
	if testing {
		gtx.Execute(op.InvalidateCmd{At: e.until})
	}
	if e.preview.Src.Size().X == 0 || e.previewSeconds != n.Seconds || e.previewStar != testing || e.previewTokens != n.Tokens {
		sample := appearance.Notice{Title: "Precision", Detail: fmt.Sprintf("Expires in %ds", n.Seconds)}
		if testing {
			sample = appearance.Notice{Title: "Scorching Star", Detail: fmt.Sprintf("%d tokens left", n.Tokens)}
		}
		e.preview = widget.Image{Src: paint.NewImageOp(appearance.NoticeImage([]appearance.Notice{sample})), Fit: widget.Contain}
		e.previewSeconds, e.previewStar, e.previewTokens = n.Seconds, testing, n.Tokens
	}
	preview := func(g layout.Context) layout.Dimensions {
		size := image.Pt(g.Constraints.Max.X, g.Dp(120))
		fillRounded(g, size, 8, rgb(0x101012))
		g.Constraints = layout.Exact(size)
		return layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
			g.Constraints = layout.Exact(image.Pt(min(g.Constraints.Max.X, g.Dp(256)), g.Dp(60)))
			return e.preview.Layout(g)
		})
	}
	rows := []layout.FlexChild{layout.Rigid(func(g layout.Context) layout.Dimensions {
		return e.expand.Layout(g, func(g layout.Context) layout.Dimensions {
			symbol := "−"
			if e.collapsed {
				symbol = "+"
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(g, layout.Flexed(1, func(g layout.Context) layout.Dimensions { return s.cardHeading(g, "Buff expiry") }), layout.Rigid(func(g layout.Context) layout.Dimensions { return s.label(g, symbol, 18, font.Medium, black.muted) }))
		})
	})}
	if !e.collapsed {
		rows = append(rows, step(0, n.Seconds, 15, "sec"), toggle(2, "Precision", n.Precision), toggle(3, "Red Boost", n.RedBoost), toggle(4, "Focus", n.Focus))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(12)}.Layout(gtx,
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return s.label(g, "Notifications", 24, font.Bold, black.text)
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return watermarkColumns(g, card(toggle(0, "Enable notifications", n.Enabled)), card(toggle(1, "Sound", n.Sound)))
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return watermarkColumns(g, card(
				layout.Rigid(func(g layout.Context) layout.Dimensions { return s.cardHeading(g, "Preview") }),
				layout.Rigid(preview),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					label := "Test notification"
					if testing {
						label = "Playing test…"
					}
					g.Constraints.Min.X = g.Constraints.Max.X
					return s.watermarkButton(g, &e.test, label, !testing)
				}),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					return s.label(g, "Adjust position, size and opacity in HUD Editor.", 12, font.Normal, black.muted)
				})),
				func(g layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(12)}.Layout(g, layout.Rigid(card(rows...)), layout.Rigid(card(toggle(5, "Scorching Star", n.ScorchingStar), step(1, n.Tokens, 30, "tokens"))))
				})
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions { return s.label(g, e.status, 12, font.Normal, black.muted) }))
}
