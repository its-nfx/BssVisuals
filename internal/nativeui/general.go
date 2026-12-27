package nativeui

import (
	"image"
	"image/color"
	"math"
	"net/http"

	"bssvisuals/internal/appearance"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type generalOption struct {
	value, label string
	click        widget.Clickable
}

type generalDropdown struct {
	title, value, selected string
	options                []generalOption
	trigger                widget.Clickable
	open                   bool
	disabled               bool
	hover, arrow           tween
}

type generalEditor struct {
	status  string
	font    generalDropdown
	hud     generalDropdown
	accent  generalDropdown
	enabled bool
}

func newGeneralDropdown(title, selected string, options [][2]string) generalDropdown {
	d := generalDropdown{title: title, value: selected}
	for _, option := range options {
		d.options = append(d.options, generalOption{value: option[0], label: option[1]})
	}
	return d
}

func newGeneralEditor() generalEditor {
	return generalEditor{
		font: newGeneralDropdown("Font", appearance.FontInter, [][2]string{
			{appearance.FontInter, "Inter"},
			{"roboto", "Roboto"},
			{"nunito", "Nunito"},
			{"spacegrotesk", "Space Grotesk"},
			{"cormorantgaramond", "Cormorant Garamond"},
			{"jetbrainsmono", "JetBrains Mono"},
			{appearance.FontSegoe, "Segoe UI"},
			{appearance.FontArial, "Arial"},
		}),
		hud: newGeneralDropdown("HUD style", "color", [][2]string{
			{"color", "Color"},
			{"bss", "BSS Style"},
		}),
		accent: newGeneralDropdown("Accent color", appearance.AccentHoney, [][2]string{
			{appearance.AccentHoney, "Honey"},
			{appearance.AccentMint, "Mint"},
			{appearance.AccentLilac, "Lilac"},
			{appearance.AccentSky, "Sky"},
			{appearance.AccentRose, "Rose"},
			{appearance.AccentPeach, "Peach"},
		}),
	}
}

func (d *generalDropdown) labelFor(value string) string {
	for _, option := range d.options {
		if option.value == value {
			return option.label
		}
	}
	return value
}

func (e *generalEditor) syncState(state appearance.Watermark) {
	e.font.selected = state.Font
	if e.font.selected == "" {
		e.font.selected = appearance.FontInter
	}
	e.font.value = e.font.selected
	e.hud.selected = "color"
	if state.BSSStyle {
		e.hud.selected = "bss"
	}
	e.hud.value = e.hud.selected
	e.accent.selected = state.Accent
	if e.accent.selected == "" {
		e.accent.selected = appearance.AccentHoney
	}
	e.accent.value = e.accent.selected
	e.accent.disabled = state.BSSStyle
	if e.accent.disabled {
		e.accent.open = false
	}
}

func (s *shell) updateMiscPage(gtx layout.Context) {
	e := &s.miscUI
	s.watermarkUI.sync()
	state := s.watermarkUI.state
	e.enabled = true
	e.syncState(state)
	change := map[string]any{}
	for _, dropdown := range []*generalDropdown{&e.font, &e.hud, &e.accent} {
		if dropdown.disabled && dropdown.open {
			dropdown.open = false
		}
		if dropdown.trigger.Clicked(gtx) && !dropdown.disabled {
			dropdown.open = !dropdown.open
			// Закрываем остальные списки, чтобы открытым был только один.
			for _, other := range []*generalDropdown{&e.font, &e.hud, &e.accent} {
				if other != dropdown {
					other.open = false
				}
			}
		}
		if !dropdown.open {
			continue
		}
		for i := range dropdown.options {
			if dropdown.options[i].click.Clicked(gtx) {
				value := dropdown.options[i].value
				dropdown.open = false
				switch dropdown {
				case &e.font:
					if state.Font != value {
						change["font"] = value
					}
				case &e.hud:
					if state.BSSStyle != (value == "bss") {
						change["bssStyle"] = value == "bss"
					}
				case &e.accent:
					if e.accent.selected != value {
						change["accent"] = value
					}
				}
			}
		}
	}
	if len(change) == 0 {
		return
	}
	var updated appearance.Watermark
	if err := s.watermarkUI.connection.request(http.MethodPut, "/api/watermark", change, &updated); err != nil {
		e.status = err.Error()
		return
	}
	e.status = ""
	s.watermarkUI.state = updated
	e.syncState(updated)
}

func (e *generalEditor) closeDropdowns() {
	e.font.open, e.hud.open, e.accent.open = false, false, false
}

func (s *shell) syncGeneralDropdowns(gtx layout.Context) {
	e := &s.miscUI
	e.syncState(s.watermarkUI.state)
	for _, dropdown := range []*generalDropdown{&e.font, &e.hud, &e.accent} {
		target := float32(0)
		if !dropdown.disabled && (dropdown.trigger.Hovered() || dropdown.trigger.Pressed() || dropdown.open) {
			target = 1
		}
		dropdown.hover.set(gtx, target, s.motion.duration(s.motion.hover), s.motion.easing)
		arrow := float32(0)
		if dropdown.open {
			arrow = 1
		}
		dropdown.arrow.set(gtx, arrow, s.motion.duration(s.motion.hover), s.motion.easing)
	}
}

func (s *shell) miscPage(gtx layout.Context, interactive bool) layout.Dimensions {
	if !interactive {
		gtx = gtx.Disabled()
	}
	e := &s.miscUI
	s.syncGeneralDropdowns(gtx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.label(gtx, "Misc", 24, font.Bold, black.text)
		}), gap(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.label(gtx, "Choose the font and accent color for your settings and in-game overlays.", 12, font.Normal, black.muted)
					}), gap(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.generalDropdownField(gtx, &e.font)
					}), gap(14),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.generalDropdownField(gtx, &e.hud)
					}), gap(14),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.generalDropdownField(gtx, &e.accent)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if e.status == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return s.label(gtx, e.status, 12, font.Normal, rgb(0xf19a91))
						})
					}),
				)
			})
		}),
	)
}

func (s *shell) generalDropdownField(gtx layout.Context, dropdown *generalDropdown) layout.Dimensions {
	width := gtx.Constraints.Max.X
	field := func(gtx layout.Context) layout.Dimensions {
		triggerGtx := gtx
		if dropdown.disabled {
			triggerGtx = triggerGtx.Disabled()
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(triggerGtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.label(gtx, dropdown.title, 13, font.SemiBold, black.text)
			}), gap(7),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.generalSelectTrigger(gtx, dropdown)
			}))
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(field),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !dropdown.open {
				return layout.Dimensions{}
			}
			openGtx := gtx
			if dropdown.disabled {
				openGtx = openGtx.Disabled()
			}
			openGtx.Constraints.Min.X = width
			openGtx.Constraints.Max.X = width
			return s.generalDropdownMenu(openGtx, dropdown)
		}))
	if dropdown.open {
		watchPopup(gtx, &s.popupContent, dims.Size)
	}
	return dims
}

func (s *shell) generalSelectTrigger(gtx layout.Context, dropdown *generalDropdown) layout.Dimensions {
	clickGtx := gtx
	if dropdown.disabled {
		clickGtx = clickGtx.Disabled()
	}
	return dropdown.trigger.Layout(clickGtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.SelectedOp(dropdown.open).Add(gtx.Ops)
		semantic.LabelOp(dropdown.title + ": " + dropdown.labelFor(dropdown.selected)).Add(gtx.Ops)
		semantic.EnabledOp(!dropdown.disabled).Add(gtx.Ops)
		accent := rgb(appearance.AccentRGB(s.watermarkUI.state.Accent))
		hover := dropdown.hover.value(gtx.Now)
		border := blendColor(blendColor(black.border, black.muted, 0.35), accent, hover)
		bg := blendColor(black.raised, black.hover, hover)
		fg := black.text
		if dropdown.disabled {
			border = blendColor(black.border, black.background, 0.35)
			bg = blendColor(black.raised, black.background, 0.45)
			fg = black.muted
		}
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(36))
			fillRounded(gtx, size, 8, border)
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(7)).Op(gtx.Ops))
			if gtx.Focused(&dropdown.trigger) && !dropdown.disabled {
				focusOutline(gtx, size, 8, black.muted)
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return s.label(gtx, dropdown.labelFor(dropdown.selected), 13, font.Medium, fg)
						})
					}), gap(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.generalChevron(gtx, dropdown.arrow.value(gtx.Now), fg)
					}))
			})
		})
	})
}

// generalChevron рисует уголок, плавно поворачивающийся при открытии списка.
func (s *shell) generalChevron(gtx layout.Context, progress float32, fg color.NRGBA) layout.Dimensions {
	size := gtx.Dp(14)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	center := float32(size) / 2
	angle := float32(math.Pi) * progress
	points := [][2]float32{
		{center - 4, center - 2},
		{center, center + 2},
		{center + 4, center - 2},
	}
	sin, cos := float32(math.Sin(float64(angle))), float32(math.Cos(float64(angle)))
	rotate := func(point [2]float32) f32.Point {
		x, y := point[0]-center, point[1]-center
		return f32.Pt(center+x*cos-y*sin, center+x*sin+y*cos)
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(rotate(points[0]))
	path.LineTo(rotate(points[1]))
	path.LineTo(rotate(points[2]))
	width := float32(max(1, gtx.Dp(1.5)))
	paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: path.End(), Width: width}.Op())
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (s *shell) generalDropdownMenu(gtx layout.Context, dropdown *generalDropdown) layout.Dimensions {
	rowHeight := gtx.Dp(32)
	width := gtx.Constraints.Max.X
	height := len(dropdown.options)*rowHeight + gtx.Dp(8)
	gtx.Constraints.Min = image.Pt(width, height)
	gtx.Constraints.Max = gtx.Constraints.Min
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRounded(gtx, gtx.Constraints.Min, 8, rgb(0x565656))
		inner := image.Rect(1, 1, width-1, height-1)
		paint.FillShape(gtx.Ops, black.raised, clip.UniformRRect(inner, gtx.Dp(7)).Op(gtx.Ops))
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(dropdown.options))
			for i := range dropdown.options {
				option := &dropdown.options[i]
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.generalDropdownOption(gtx, dropdown, option, i)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (s *shell) generalDropdownOption(gtx layout.Context, dropdown *generalDropdown, option *generalOption, index int) layout.Dimensions {
	selected := option.value == dropdown.selected
	rowHeight := gtx.Dp(32)
	width := gtx.Constraints.Max.X
	return option.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		semantic.LabelOp(option.label).Add(gtx.Ops)
		size := image.Pt(width, rowHeight)
		if option.click.Hovered() || option.click.Pressed() {
			fillRounded(gtx, size, 5, black.hover)
		}
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					fg := black.text
					if selected {
						fg = rgb(appearance.AccentRGB(s.watermarkUI.state.Accent))
					}
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = 0
						return s.label(gtx, option.label, 13, font.Medium, fg)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !selected {
						return layout.Dimensions{}
					}
					return fixedIcon(gtx, newIcon(icons.NavigationCheck), 14, rgb(appearance.AccentRGB(s.watermarkUI.state.Accent)))
				}))
		})
	})
}

func boolValue(value bool) int {
	if value {
		return 1
	}
	return 0
}
