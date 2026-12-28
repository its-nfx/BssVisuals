package nativeui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"bssvisuals/internal/crafting"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func craftNumber(n int64) string {
	text := strconv.FormatInt(n, 10)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

func craftLine(gtx layout.Context, children ...layout.FlexChild) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
func craftColumn(gtx layout.Context, children ...layout.FlexChild) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
func (s *shell) craftIcon(id string, size unit.Dp) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		img := s.craftUI.icon(id)
		if img.Src.Size().X == 0 {
			return fixedIcon(gtx, newIcon(icons.ActionBuild), size-4, black.muted)
		}
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return img.Layout(gtx)
	})
}

func (s *shell) craftPage(gtx layout.Context) layout.Dimensions {
	e := &s.craftUI
	e.init()
	return craftColumn(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return craftLine(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.label(gtx, "Crafting Calculator", 24, font.Bold, black.text)
			}), gap(10),
				layout.Rigid(s.configText("BETA", font.Bold, rgb(0xffcb70))), layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !e.synced {
						gtx = gtx.Disabled()
						defer paint.PushOpacity(gtx.Ops, .48).Pop()
					}
					title := "Scan inventory"
					if e.pending != nil {
						title = "Scanning…"
					}
					return s.configsButton(gtx, &e.scan, icons.ImageCenterFocusStrong, title, false)
				}))
		}), gap(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
				return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return e.picker.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						title := "Select a recipe"
						if r, ok, _ := crafting.RecipeByID(e.selected); ok {
							title = r.Name
						}
						fg := black.text
						if e.picker.Hovered() {
							fg = rgb(0xffcb70)
						}
						return craftLine(gtx, s.craftIcon(e.selected, 30), gap(6), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, title, 16, font.SemiBold, fg) }), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return fixedIcon(gtx, newIcon(icons.NavigationExpandMore), 20, fg)
						}))
					})
				}), gap(20), layout.Rigid(s.configText("Amount", font.Medium, black.muted)), gap(9),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.configsIconButton(gtx, &e.minus, icons.ContentRemove, "Decrease amount")
					}), gap(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Dp(65)
						return s.configsEditorBox(gtx, &e.amount, "1")
					}), gap(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.configsIconButton(gtx, &e.plus, icons.ContentAdd, "Increase amount")
					}))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			msg := e.status
			if msg == "" && !e.synced {
				msg = "Enable Roblox Sync on Overview to scan inventory."
			}
			if msg == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, msg, 12, font.Medium, rgb(0xffcb70)) })
		}), gap(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			progress := s.motion.presence(gtx, &e.resultMotion, true)
			defer paint.PushOpacity(gtx.Ops, .45+.55*progress).Pop()
			defer op.Offset(image.Pt(0, int(float32(gtx.Dp(6))*(1-progress)))).Push(gtx.Ops).Pop()
			return layout.Flex{}.Layout(gtx, layout.Flexed(.59, func(gtx layout.Context) layout.Dimensions { return s.panel(gtx, s.craftTree) }), gap(12),
				layout.Flexed(.41, func(gtx layout.Context) layout.Dimensions {
					return craftColumn(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.panel(gtx, s.craftMissing) }), gap(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.panel(gtx, s.craftSaved) }))
				}))
		}))
}

func (s *shell) craftTree(gtx layout.Context) layout.Dimensions {
	e := &s.craftUI
	result := e.result
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.cardHeading(gtx, "Ingredients") }), layout.Rigid(s.configText("Have / Need", font.Medium, black.muted)))
	}), gap(10), layout.Rigid(s.rule)}
	if result.RecipeID == "" {
		children = append(children, gap(18), layout.Rigid(s.configText("Choose a recipe to see its ingredients.", font.Normal, black.muted)), gap(12))
	} else {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.craftRows(gtx, result.Ingredients, 0) }))
		if result.HoneyCost > 0 {
			children = append(children, layout.Rigid(s.rule), gap(10), layout.Rigid(s.configText("Honey   "+craftNumber(result.HoneyCost), font.SemiBold, rgb(0xffcb70))))
		}
		if result.Unlock != "" {
			children = append(children, gap(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.label(gtx, "Unlock: "+result.Unlock, 12, font.Normal, black.muted)
			}))
		}
	}
	return craftColumn(gtx, children...)
}

func (s *shell) craftRows(gtx layout.Context, rows []crafting.ItemRow, depth int) layout.Dimensions {
	e := &s.craftUI
	var children []layout.FlexChild
	for i, row := range rows {
		key := row.Path
		if e.branches == nil {
			e.branches = map[string]*craftBranch{}
		}
		b := e.branches[key]
		if b == nil {
			b = &craftBranch{}
			e.branches[key] = b
		}
		if i > 0 {
			children = append(children, layout.Rigid(s.rule))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if b.click.Hovered() {
				fillRounded(gtx, image.Pt(gtx.Constraints.Max.X, gtx.Dp(40)), 6, black.hover)
			}
			return layout.Inset{Top: 9, Bottom: 9, Left: unit.Dp(min(depth, 3) * 14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				count := craftNumber(row.Have)
				if _, known := e.saved[row.Item]; !known && !e.example {
					count = "Unread"
				}
				fg := rgb(0x89dfb0)
				if row.Missing > 0 {
					fg = rgb(0xff958b)
				}
				name := func(gtx layout.Context) layout.Dimensions {
					return craftLine(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if len(row.Children) == 0 {
							return layout.Dimensions{Size: image.Pt(gtx.Dp(16), 1)}
						}
						arrow := icons.NavigationExpandMore
						if b.collapsed {
							arrow = icons.NavigationChevronRight
						}
						return fixedIcon(gtx, newIcon(arrow), 16, black.muted)
					}), gap(4), s.craftIcon(row.Item, 22), gap(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, row.Name, 13, font.Medium, black.text) }))
				}
				return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(row.Children) > 0 {
						return b.click.Layout(gtx, name)
					}
					return name(gtx)
				}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.craftExcludeButton(gtx, b, row)
				}), gap(4),
					layout.Rigid(s.configText(count+" / "+craftNumber(row.Required), font.SemiBold, black.text)), gap(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						icon := icons.ActionCheckCircle
						if row.Missing > 0 {
							icon = icons.AlertError
						}
						return fixedIcon(gtx, newIcon(icon), 16, fg)
					}))
			})
		}))
		if len(row.Children) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsReveal(gtx, &b.motion, !b.collapsed, func(gtx layout.Context) layout.Dimensions { return s.craftRows(gtx, row.Children, depth+1) })
			}))
		}
	}
	return craftColumn(gtx, children...)
}

func (s *shell) craftExcludeButton(gtx layout.Context, b *craftBranch, row crafting.ItemRow) layout.Dimensions {
	if !row.Excluded && len(row.Children) == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return b.exclude.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			label, fg, bg := "Exclude", black.text, black.raised
			if row.Excluded {
				label, fg = "Include", rgb(0xffcb70)
				bg = blendColor(bg, fg, .1)
			}
			if b.exclude.Hovered() || b.exclude.Pressed() {
				bg = blendColor(bg, fg, .12)
			}
			size := image.Pt(gtx.Dp(62), gtx.Dp(24))
			fillRounded(gtx, size, 5, bg)
			gtx.Constraints = layout.Exact(size)
			return layout.Center.Layout(gtx, s.configText(label, font.Medium, fg))
		})
	})
}

func (s *shell) craftMissing(gtx layout.Context) layout.Dimensions {
	e := &s.craftUI
	title, toggle := "Missing materials", "View all base materials"
	if e.allBase {
		title, toggle = "Base materials", "Show missing only"
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.cardHeading(gtx, title) }), gap(10), layout.Rigid(s.rule)}
	if e.allBase && e.result.RecipeID != "" {
		children = append(children, gap(8), layout.Rigid(s.configText("Have / Need", font.Medium, black.muted)))
	}
	missing := false
	for _, row := range e.result.BaseMaterials {
		if !e.allBase && row.Missing == 0 {
			continue
		}
		missing = true
		children = append(children, gap(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			value, fg := craftNumber(row.Missing), rgb(0xff958b)
			if e.allBase {
				have := craftNumber(row.Have)
				if _, ok := e.saved[row.Item]; !ok && !e.example {
					have = "Unread"
				}
				value = have + " / " + craftNumber(row.Required)
				if row.Missing == 0 {
					fg = black.text
				}
			}
			return craftLine(gtx, s.craftIcon(row.Item, 22), gap(8), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, row.Name, 13, font.Medium, black.text) }), gap(4), layout.Rigid(s.configText(value, font.Bold, fg)))
		}))
	}
	note := ""
	if !missing {
		note = "All materials available"
		if e.result.RecipeID == "" {
			note = "No recipe selected"
		}
	} else if !e.example {
		for _, row := range e.result.BaseMaterials {
			if _, ok := e.saved[row.Item]; !ok {
				note = "Unread counts are estimated as zero."
				break
			}
		}
	}
	if note != "" {
		children = append(children, gap(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.label(gtx, note, 12, font.Normal, black.muted) }))
	}
	if e.result.RecipeID != "" {
		children = append(children, gap(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.watermarkButton(gtx, &e.baseToggle, toggle, true) }))
	}
	return craftColumn(gtx, children...)
}

func (s *shell) craftSaved(gtx layout.Context) layout.Dimensions {
	e := &s.craftUI
	title, toggle := "Saved inventory", "Use example"
	details := strconv.Itoa(len(e.saved)) + " items"
	if !e.lastSaved.IsZero() {
		details += "   ·   " + e.lastSaved.Format("02 Jan, 15:04")
	}
	if e.example {
		title, toggle, details = "Example inventory", "Use saved", "Sample counts only"
	}
	return craftColumn(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.cardHeading(gtx, title) }), gap(8), layout.Rigid(s.configText(details, font.Normal, black.muted)), gap(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.watermarkButton(gtx, &e.view, "View inventory", true)
		}), gap(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.watermarkButton(gtx, &e.sample, toggle, true) }), gap(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.watermarkButton(gtx, &e.logs, "Scan logs", true) }))
		}))
}

func (s *shell) craftModal(gtx layout.Context) {
	e := &s.craftUI
	progress := s.motion.presence(gtx, &e.dialogMotion, true)
	defer paint.PushOpacity(gtx.Ops, progress).Pop()
	paint.Fill(gtx.Ops, color.NRGBA{A: 170})
	defer op.Offset(image.Pt(0, int(float32(gtx.Dp(12))*(1-progress)))).Push(gtx.Ops).Pop()
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(min(gtx.Dp(500), gtx.Constraints.Max.X-gtx.Dp(40)), min(gtx.Dp(540), gtx.Constraints.Max.Y-gtx.Dp(48))))
		defer watchPopup(gtx, &s.popupContent, gtx.Constraints.Max)
		return s.panel(gtx, func(gtx layout.Context) layout.Dimensions {
			items := e.recipes
			editing := e.modal == "Inventory"
			example := e.modal == "Example inventory"
			counts := crafting.ExampleInventory()
			if editing || example {
				items = e.materials
			}
			if e.review != nil {
				items = e.review
			}
			query := strings.ToLower(strings.TrimSpace(e.search.Text()))
			var visible []*craftItem
			for _, item := range items {
				if _, ok := counts[item.id]; example && !ok {
					continue
				}
				if strings.Contains(strings.ToLower(item.name+" "+item.category), query) {
					visible = append(visible, item)
				}
			}
			return craftColumn(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.cardHeading(gtx, e.modal) }), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.configsIconButton(gtx, &e.cancel, icons.NavigationClose, "Close")
				}))
			}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if e.unread == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return s.label(gtx, "Could not scan "+strconv.Itoa(e.unread)+" of "+strconv.Itoa(len(items))+" items. Enter counts manually or leave blank if unknown.", 13, font.Medium, rgb(0xffcb70))
				})
			}), gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.configsEditorBox(gtx, &e.search, "Search…") }), gap(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(visible) == 0 {
						return layout.Center.Layout(gtx, s.configText("No matches", font.Medium, black.muted))
					}
					defer e.wheel.smooth(gtx, &e.list.List, len(visible), s.motion.enabled)()
					return material.List(s.theme, &e.list).Layout(gtx, len(visible), func(gtx layout.Context, i int) layout.Dimensions {
						item := visible[i]
						draw := func(gtx layout.Context) layout.Dimensions {
							if item.click.Hovered() {
								fillRounded(gtx, image.Pt(gtx.Constraints.Max.X, gtx.Dp(38)), 6, black.hover)
							}
							return layout.Inset{Top: 5, Bottom: 5, Left: 6, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return craftLine(gtx, s.craftIcon(item.id, 26), gap(10), layout.Flexed(1, s.configText(item.name, font.SemiBold, black.text)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if example {
										return s.configText(craftNumber(counts[item.id]), font.SemiBold, black.text)(gtx)
									}
									if !editing {
										return s.configText(item.category, font.Normal, black.muted)(gtx)
									}
									gtx.Constraints.Max.X = gtx.Dp(145)
									hint := "Unread"
									if e.review != nil {
										hint = "Enter count"
									}
									return s.configsEditorBox(gtx, &item.input, hint)
								}))
							})
						}
						if editing || example {
							return draw(gtx)
						}
						return item.click.Layout(gtx, draw)
					})
				}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !editing {
						return layout.Dimensions{}
					}
					msg := e.note
					if e.validation != "" {
						msg = e.validation
					}
					return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return craftLine(gtx, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, msg, 12, font.Normal, black.muted) }), gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return s.configsButton(gtx, &e.apply, icons.ActionDone, "Apply counts", false)
						}))
					})
				}))
		})
	})
}
