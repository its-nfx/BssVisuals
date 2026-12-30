package nativeui

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func (s *shell) page(gtx layout.Context) layout.Dimensions {
	return s.pageFor(gtx, s.selected, s.sectionSelection[s.selected], true)
}

func (s *shell) pageFor(gtx layout.Context, index, section int, interactive bool) layout.Dimensions {
	if len(s.sections[index]) > 0 {
		if s.sections[index][section].id == "tools/crafting" {
			if !interactive || s.craftUI.pending != nil {
				gtx = gtx.Disabled()
			}
			return s.craftPage(gtx)
		}
		if s.sections[index][section].id == "visuals/watermark" {
			return s.watermarkPage(gtx, interactive)
		}
		if s.sections[index][section].id == "visuals/buffs" {
			return s.buffPanelPage(gtx, interactive)
		}
		if s.sections[index][section].id == "visuals/hud" {
			return s.hudEditorPage(gtx, interactive)
		}
		if s.sections[index][section].id == "visuals/notifications" {
			return s.notificationsPage(gtx, interactive)
		}
		if s.sections[index][section].id == "visuals/general" {
			return s.miscPage(gtx, interactive)
		}
		if s.sections[index][section].id == "config" {
			return s.configsPage(gtx, interactive)
		}
		return s.sectionPreview(gtx, &s.sections[index][section])
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.label(gtx, s.tabs[index].name, 24, font.Bold, black.text)
		}), gap(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch index {
			case 0:
				return s.overview(gtx, interactive)
			case 4:
				if !interactive {
					gtx = gtx.Disabled()
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(s.autoSyncCard), gap(12),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.openDebugPanel == nil {
							gtx = gtx.Disabled()
						}
						return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return s.label(gtx, "Debug Panel", 16, font.Bold, black.text)
										}), gap(4),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return s.label(gtx, "Preview fonts and adjust interface animations in real time.", 13, font.Normal, black.muted)
										}))
								}), gap(16),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return s.configsButton(gtx, &s.debugButton, icons.ActionOpenInNew, "Open Debug Panel", false)
								}))
						})
					}))
			default:
				return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.label(gtx, "Coming soon", 14, font.Medium, black.muted)
				})
			}
		}),
	)
}

func (s *shell) autoSyncCard(gtx layout.Context) layout.Dimensions {
	o := &s.overviewUI
	if o.info.SetAutoSync == nil {
		gtx = gtx.Disabled()
	}
	return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.watermarkToggle(gtx, "Auto Sync", o.syncState.AutoSync, &o.autoSwitch, &o.autoMotion)
			}), gap(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if o.autoError != "" {
					return s.label(gtx, o.autoError, 13, font.Normal, rgb(0xd98282))
				}
				return s.label(gtx, "Connect automatically when Honey and Pollen appear in Bee Swarm Simulator.", 13, font.Normal, black.muted)
			}))
	})
}

func (s *shell) panel(gtx layout.Context, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		fillRounded(gtx, size, 12, black.border)
		inner := image.Rect(1, 1, size.X-1, size.Y-1)
		paint.FillShape(gtx.Ops, black.surface, clip.UniformRRect(inner, gtx.Dp(11)).Op(gtx.Ops))
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(16).Layout(gtx, content)
	})
}

func (s *shell) rule(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)
	paint.FillShape(gtx.Ops, black.divider, clip.Rect{Max: size}.Op())
	return layout.Dimensions{Size: size}
}
