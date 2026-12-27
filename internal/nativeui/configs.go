package nativeui

import (
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bssvisuals/internal/appearance"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

const (
	configsRowHeight  = 54
	configsHeaderSize = 36
)

type configProfile struct {
	Name     string `json:"name"`
	Modified int64  `json:"modified"`
	Size     int64  `json:"size"`
	Active   bool   `json:"active"`
}

type configRow struct {
	menuMotion, hoverMotion                                tween
	profile                                                configProfile
	load, menu, save, rename, deleteButton, export         widget.Clickable
	renameSave, renameCancel, confirmDelete, confirmCancel widget.Clickable
}

type configFileResult struct {
	path string
	data []byte
	err  error
}

type configsEditor struct {
	unsaved                               bool
	nextCheck                             time.Time
	formMotion                            tween
	active                                bool
	loaded                                bool
	rows                                  []configRow
	status                                string
	search                                widget.Editor
	newButton, importButton, exportButton widget.Clickable

	newOpen                    bool
	newName                    widget.Editor
	createButton, cancelButton widget.Clickable
	menuIndex, renameIndex     int
	deleteIndex                int
	renameName                 widget.Editor
	chooseImport               func() (string, error)
	chooseExport               func(string) (string, error)
	invalidate                 func()
	importResult, exportResult chan configFileResult
}

func newConfigsEditor() configsEditor {
	e := configsEditor{menuIndex: -1, renameIndex: -1, deleteIndex: -1}
	e.search.SingleLine = true
	e.search.MaxLen = 80
	e.newName.SingleLine = true
	e.newName.MaxLen = 110
	e.renameName.SingleLine = true
	e.renameName.MaxLen = 110
	return e
}

func normalizeProfileName(value string) string {
	name := strings.TrimSpace(value)
	if name == "" {
		return ""
	}
	if !strings.HasSuffix(strings.ToLower(name), ".bssv") {
		name += ".bssv"
	}
	return name
}

func profileBaseName(name string) string {
	if len(name) > len(".bssv") && strings.EqualFold(filepath.Ext(name), ".bssv") {
		return name[:len(name)-len(".bssv")]
	}
	return name
}

func (e *configsEditor) indexOf(name string) int {
	for i := range e.rows {
		if strings.EqualFold(e.rows[i].profile.Name, name) {
			return i
		}
	}
	return -1
}

func (e *configsEditor) visibleIndices() []int {
	query := strings.ToLower(strings.TrimSpace(e.search.Text()))
	indices := make([]int, 0, len(e.rows))
	for i := range e.rows {
		if query == "" || strings.Contains(strings.ToLower(e.rows[i].profile.Name), query) {
			indices = append(indices, i)
		}
	}
	return indices
}

func (e *configsEditor) visibleRows() []*configRow {
	indices := e.visibleIndices()
	rows := make([]*configRow, 0, len(indices))
	for _, index := range indices {
		rows = append(rows, &e.rows[index])
	}
	return rows
}

func (e *configsEditor) activeName() string {
	for i := range e.rows {
		if e.rows[i].profile.Active {
			return e.rows[i].profile.Name
		}
	}
	return ""
}

func (s *shell) loadConfigsProfiles() {
	e := &s.configsUI
	var list []configProfile
	if err := s.watermarkUI.connection.request(http.MethodGet, "/api/profiles/info", nil, &list); err != nil {
		e.status = err.Error()
		return
	}
	e.status = ""
	e.rows = make([]configRow, len(list))
	for i := range list {
		e.rows[i].profile = list[i]
	}
	e.loaded = true
	e.nextCheck = time.Time{}
	e.menuIndex, e.renameIndex, e.deleteIndex = -1, -1, -1
}

func (s *shell) updateConfigs(gtx layout.Context) {
	e := &s.configsUI
	defer func() {
		// После обработки действий сверяем профиль тем же способом, что и Overview.
		read := s.overviewUI.info.ProfileName
		if read == nil {
			return
		}
		if !gtx.Now.Before(e.nextCheck) {
			name := e.activeName()
			e.unsaved = name != "" && read() == "Current.bssv"
			e.nextCheck = gtx.Now.Add(time.Second)
		}
		gtx.Execute(op.InvalidateCmd{At: e.nextCheck})
	}()
	if !e.active {
		e.active = true
		s.loadConfigsProfiles()
	}
	s.pollConfigFiles(gtx)
	for {
		if _, ok := e.search.Update(gtx); !ok {
			break
		}
	}
	if e.newButton.Clicked(gtx) {
		e.newOpen = !e.newOpen
		e.status = ""
		e.newName.SetText("")
		if e.newOpen {
			gtx.Execute(key.FocusCmd{Tag: &e.newName})
			e.menuIndex, e.renameIndex, e.deleteIndex = -1, -1, -1
		} else {
			gtx.Execute(key.FocusCmd{})
		}
	}
	if e.newOpen {
		submit := false
		for {
			event, ok := e.newName.Update(gtx)
			if !ok {
				break
			}
			if _, ok := event.(widget.SubmitEvent); ok {
				submit = true
			}
		}
		if submit || e.createButton.Clicked(gtx) {
			s.createConfigProfile(gtx)
		}
		if e.cancelButton.Clicked(gtx) {
			e.newOpen = false
			e.newName.SetText("")
			gtx.Execute(key.FocusCmd{})
		}
	}
	if e.importButton.Clicked(gtx) {
		s.startConfigImport()
	}
	if e.exportButton.Clicked(gtx) {
		name := e.activeName()
		if name == "" {
			name = ""
		}
		s.startConfigExport(gtx, name)
	}
	for i := range e.rows {
		row := &e.rows[i]
		name := row.profile.Name
		if row.load.Clicked(gtx) {
			s.loadConfigProfile(name)
			return
		}
		if row.menu.Clicked(gtx) {
			if e.menuIndex == i {
				e.menuIndex = -1
			} else {
				e.menuIndex = i
				e.renameIndex, e.deleteIndex = -1, -1
			}
		}
		if e.menuIndex == i {
			if row.save.Clicked(gtx) {
				e.menuIndex = -1
				s.profileAction("save", map[string]string{"name": name})
				return
			}
			if row.rename.Clicked(gtx) {
				e.menuIndex = -1
				e.renameIndex = i
				e.renameName.SetText(profileBaseName(name))
				gtx.Execute(key.FocusCmd{Tag: &e.renameName})
			}
			if row.export.Clicked(gtx) {
				e.menuIndex = -1
				s.startConfigExport(gtx, name)
			}
			if row.deleteButton.Clicked(gtx) {
				e.menuIndex = -1
				e.deleteIndex = i
			}
		}
		if e.renameIndex == i {
			submit := false
			for {
				event, ok := e.renameName.Update(gtx)
				if !ok {
					break
				}
				if _, ok := event.(widget.SubmitEvent); ok {
					submit = true
				}
			}
			if submit || row.renameSave.Clicked(gtx) {
				newName := normalizeProfileName(e.renameName.Text())
				if newName == "" {
					e.status = "Choose a valid profile name."
				} else {
					e.renameIndex = -1
					gtx.Execute(key.FocusCmd{})
					if !strings.EqualFold(newName, name) {
						s.profileAction("rename", map[string]string{"name": name, "newName": newName})
						return
					}
				}
			}
			if row.renameCancel.Clicked(gtx) {
				e.renameIndex = -1
				gtx.Execute(key.FocusCmd{})
			}
		}
		if e.deleteIndex == i {
			if row.confirmDelete.Clicked(gtx) {
				e.deleteIndex = -1
				s.profileAction("delete", map[string]string{"name": name})
				return
			}
			if row.confirmCancel.Clicked(gtx) {
				e.deleteIndex = -1
			}
		}
	}
}

func (s *shell) leaveConfigs(gtx layout.Context) {
	e := &s.configsUI
	if e.active {
		e.active = false
		e.newOpen = false
		e.menuIndex, e.renameIndex, e.deleteIndex = -1, -1, -1
		gtx.Execute(key.FocusCmd{})
	}
}

func (s *shell) createConfigProfile(gtx layout.Context) {
	e := &s.configsUI
	name := normalizeProfileName(e.newName.Text())
	if name == "" {
		e.status = "Choose a valid profile name."
		return
	}
	if err := s.watermarkUI.connection.request(http.MethodPost, "/api/profiles/create", map[string]string{"name": name}, nil); err != nil {
		e.status = err.Error()
		return
	}
	e.newOpen = false
	e.newName.SetText("")
	gtx.Execute(key.FocusCmd{})
	s.loadConfigsProfiles()
}

func (s *shell) profileAction(action string, payload map[string]string) {
	e := &s.configsUI
	if err := s.watermarkUI.connection.request(http.MethodPost, "/api/profiles/"+action, payload, nil); err != nil {
		e.status = err.Error()
		return
	}
	e.status = ""
	s.loadConfigsProfiles()
}

func (s *shell) loadConfigProfile(name string) {
	e := &s.configsUI
	var state appearance.Watermark
	if err := s.watermarkUI.connection.request(http.MethodPost, "/api/profiles/load", map[string]string{"name": name}, &state); err != nil {
		e.status = err.Error()
		return
	}
	e.status = ""
	s.watermarkUI.state = state
	s.watermarkUI.sync()
	s.loadConfigsProfiles()
}

// startConfigImport РѕС‚РєСЂС‹РІР°РµС‚ СЃРёСЃС‚РµРјРЅС‹Р№ РґРёР°Р»РѕРі РІРЅРµ РєР°РґСЂР° Gio, С‡С‚РѕР±С‹ РѕРєРЅРѕ
// РїСЂРѕРґРѕР»Р¶Р°Р»Рѕ РѕР±СЂР°Р±Р°С‚С‹РІР°С‚СЊ СЃРѕРѕР±С‰РµРЅРёСЏ РјРѕРґР°Р»СЊРЅРѕРіРѕ РѕРєРЅР° Windows.
func (s *shell) startConfigImport() {
	e := &s.configsUI
	if e.chooseImport == nil || e.importResult != nil {
		return
	}
	choose, invalidate := e.chooseImport, e.invalidate
	done := make(chan configFileResult, 1)
	e.importResult = done
	go func() {
		path, err := choose()
		result := configFileResult{err: err}
		if err == nil && path != "" {
			result.path = path
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				result.err = fmt.Errorf("Could not read the profile.")
			} else if len(data) > 64<<10 {
				result.err = fmt.Errorf("Choose a profile up to 64 KB.")
			} else {
				result.data = data
			}
		}
		done <- result
		if invalidate != nil {
			invalidate()
		}
	}()
}

func (s *shell) startConfigExport(gtx layout.Context, name string) {
	e := &s.configsUI
	if e.chooseExport == nil || e.exportResult != nil {
		return
	}
	connection := s.watermarkUI.connection
	choose, invalidate := e.chooseExport, e.invalidate
	defaultName := name
	if defaultName == "" {
		defaultName = "Current.bssv"
	}
	done := make(chan configFileResult, 1)
	e.exportResult = done
	go func() {
		path, err := choose(defaultName)
		result := configFileResult{err: err}
		if err == nil && path != "" {
			result.path = path
			query := ""
			if name != "" {
				query = "?name=" + url.QueryEscape(name)
			}
			data, getErr := connection.raw("/api/profiles/export" + query)
			if getErr != nil {
				result.err = getErr
			} else if writeErr := os.WriteFile(path, data, 0600); writeErr != nil {
				result.err = fmt.Errorf("Could not write the profile.")
			}
		}
		done <- result
		if invalidate != nil {
			invalidate()
		}
	}()
	gtx.Execute(op.InvalidateCmd{})
}

func (s *shell) pollConfigFiles(gtx layout.Context) {
	e := &s.configsUI
	if e.importResult != nil {
		select {
		case result := <-e.importResult:
			e.importResult = nil
			if result.err != nil {
				e.status = result.err.Error()
			} else if result.path != "" {
				name := filepath.Base(result.path)
				if !strings.HasSuffix(strings.ToLower(name), ".bssv") {
					name += ".bssv"
				}
				payload := map[string]string{
					"name": name, "data": base64.StdEncoding.EncodeToString(result.data),
				}
				if err := s.watermarkUI.connection.request(http.MethodPost, "/api/profiles/import", payload, nil); err != nil {
					e.status = err.Error()
				} else {
					s.loadConfigsProfiles()
				}
			}
		default:
		}
	}
	if e.exportResult != nil {
		select {
		case result := <-e.exportResult:
			e.exportResult = nil
			if result.err != nil {
				e.status = result.err.Error()
			} else if result.path != "" {
				e.status = ""
			}
		default:
		}
	}
}

func (s *shell) configsPage(gtx layout.Context, interactive bool) layout.Dimensions {
	if !interactive {
		gtx = gtx.Disabled()
	}
	e := &s.configsUI
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsToolbar(gtx)
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsReveal(gtx, &e.formMotion, e.newOpen, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10}.Layout(gtx, s.configsNewProfileForm)
			})
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if e.status == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.label(gtx, e.status, 12, font.Normal, rgb(0xf19a91))
			})
		}),
		gap(20),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.label(gtx, "Saved profiles", 15, font.SemiBold, black.text)
				}), gap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fillRounded(gtx, gtx.Constraints.Min, 10, black.hover)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return s.label(gtx, fmt.Sprint(len(e.visibleIndices())), 11, font.SemiBold, black.muted)
						})
					})
				}),
				layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(s.configsSearch))
		}), gap(10), layout.Rigid(s.configsTable))
}

func (s *shell) configsReveal(gtx layout.Context, motion *tween, open bool, body layout.Widget) layout.Dimensions {
	progress := s.motion.presence(gtx, motion, open)
	if progress <= 0 {
		return layout.Dimensions{}
	}
	if progress >= 1 {
		return body(gtx)
	}
	if !open {
		gtx = gtx.Disabled()
	}
	record := op.Record(gtx.Ops)
	dims := body(gtx)
	call := record.Stop()
	dims.Size.Y = int(float32(dims.Size.Y)*progress + .5)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, progress).Pop()
	call.Add(gtx.Ops)
	return dims
}

func (s *shell) configsToolbar(gtx layout.Context) layout.Dimensions {
	e := &s.configsUI
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.label(gtx, "Configs", 24, font.Bold, black.text) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsButton(gtx, &e.importButton, icons.FileFileUpload, "Import", false)
		}), gap(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsButton(gtx, &e.exportButton, icons.FileFileDownload, "Export", false)
		}), gap(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsButton(gtx, &e.newButton, icons.ContentAdd, "New profile", false)
		}))
}

func (s *shell) configsNewProfileForm(gtx layout.Context) layout.Dimensions {
	e := &s.configsUI
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(280)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			return s.configsEditorBox(gtx, &e.newName, "Profile name")
		}), gap(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsButton(gtx, &e.createButton, icons.ContentAdd, "Create", false)
		}), gap(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsButton(gtx, &e.cancelButton, nil, "Cancel", false)
		}),
	)
}

func (s *shell) configsSearch(gtx layout.Context) layout.Dimensions {
	e := &s.configsUI
	size := image.Pt(gtx.Dp(220), gtx.Dp(34))
	focused := gtx.Focused(&e.search)
	border := black.border
	if focused {
		border = blendColor(black.border, black.muted, 0.6)
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRounded(gtx, size, 8, border)
		paint.FillShape(gtx.Ops, black.raised, clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(7)).Op(gtx.Ops))
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedIcon(gtx, newIcon(icons.ActionSearch), 15, black.muted)
				}), gap(7),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					style := material.Editor(s.theme, &e.search, "Search profiles...")
					style.TextSize = 12
					style.Color = black.text
					style.HintColor = black.muted
					return style.Layout(gtx)
				}))
		})
	})
}

func (s *shell) configsEditorBox(gtx layout.Context, editor *widget.Editor, hint string) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(34))
	focused := gtx.Focused(editor)
	border := black.border
	if focused {
		border = blendColor(black.border, black.muted, 0.6)
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fillRounded(gtx, size, 8, border)
		paint.FillShape(gtx.Ops, black.raised, clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(7)).Op(gtx.Ops))
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					style := material.Editor(s.theme, editor, hint)
					style.TextSize = 12
					style.Color = black.text
					style.HintColor = black.muted
					return style.Layout(gtx)
				}))
		})
	})
}

func (s *shell) configsButton(gtx layout.Context, button *widget.Clickable, icon []byte, label string, danger bool) layout.Dimensions {
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		fg, bg, border := black.text, black.raised, black.border
		if button == &s.configsUI.newButton || button == &s.craftUI.scan || button == &s.craftUI.apply {
			fg, bg, border = black.onAccent, black.accent, black.accent
		}
		if danger {
			fg = rgb(0xf19a91)
		}
		if button.Hovered() || button.Pressed() {
			bg = blendColor(bg, fg, .10)
			border = blendColor(border, fg, .2)
		}
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			size.Y = gtx.Dp(34)
			fillRounded(gtx, size, 8, border)
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(7)).Op(gtx.Ops))
			if gtx.Focused(button) {
				focusOutline(gtx, size, 8, black.muted)
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(34)
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
			return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					func() []layout.FlexChild {
						children := []layout.FlexChild{}
						if len(icon) > 0 {
							children = append(children,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return fixedIcon(gtx, newIcon(icon), 15, fg)
								}), gap(6))
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return s.label(gtx, label, 12, font.SemiBold, fg)
						}))
						return children
					}()...)
			})
		})
	})
}

func (s *shell) configsIconButton(gtx layout.Context, button *widget.Clickable, icon []byte, label string) layout.Dimensions {
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		bg, border := black.raised, black.border
		if button.Hovered() || button.Pressed() {
			bg = black.hover
			border = blendColor(black.border, black.muted, 0.35)
		}
		size := image.Pt(gtx.Dp(30), gtx.Dp(30))
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fillRounded(gtx, size, 7, border)
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(6)).Op(gtx.Ops))
			if gtx.Focused(button) {
				focusOutline(gtx, size, 7, black.muted)
			}
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(size)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return fixedIcon(gtx, newIcon(icon), 17, black.text)
			})
		})
	})
}

func (s *shell) configsTable(gtx layout.Context) layout.Dimensions {
	e := &s.configsUI
	width := gtx.Constraints.Max.X
	indices := e.visibleIndices()
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		size.X = width
		fillRounded(gtx, size, 12, black.border)
		paint.FillShape(gtx.Ops, black.surface, clip.UniformRRect(image.Rect(1, 1, size.X-1, size.Y-1), gtx.Dp(11)).Op(gtx.Ops))
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = width
		gtx.Constraints.Max.X = width
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsTableHeader(gtx)
			}),
		}
		if len(indices) == 0 {
			message := "No profiles found."
			if strings.TrimSpace(e.search.Text()) != "" {
				message = "No profiles match your search."
			}
			children = append(children,
				layout.Rigid(s.rule),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(64)
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return s.label(gtx, message, 13, font.Normal, black.muted)
					})
				}))
		}
		for _, index := range indices {
			index := index
			children = append(children,
				layout.Rigid(s.rule),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.configsTableRow(gtx, index)
				}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// Общая сетка для заголовков и данных. Текст измеряется по высоте шрифта.
func configColumns(gtx layout.Context, height int, name, modified, size, actions layout.Widget) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
	return layout.Inset{Left: 14, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		column := func(width int, draw layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = width
				gtx.Constraints.Max.X = width
				gtx.Constraints.Min.Y = 0
				return draw(gtx)
			})
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return name(gtx)
			}),
			column(gtx.Dp(174), modified), column(gtx.Dp(86), size), column(gtx.Dp(110), actions))
	})
}
func (s *shell) configText(value string, weight font.Weight, fg color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		label := material.Label(s.theme, 12, value)
		label.Font.Weight, label.Color, label.MaxLines = weight, fg, 1
		return label.Layout(gtx)
	}
}
func (s *shell) configsTableHeader(gtx layout.Context) layout.Dimensions {
	header := func(title string) layout.Widget { return s.configText(title, font.Medium, black.muted) }
	return configColumns(gtx, gtx.Dp(configsHeaderSize), header("Name"), header("Modified"), header("Size"), header("Actions"))
}

func (s *shell) configsTableRow(gtx layout.Context, index int) layout.Dimensions {
	e := &s.configsUI
	row := &e.rows[index]
	if e.renameIndex == index {
		return s.configsRenameRow(gtx, row)
	}
	if e.deleteIndex == index {
		return s.configsDeleteRow(gtx, row)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(configsRowHeight))
	active := row.profile.Active
	badge, tint := "Active", rgb(0x89dfb0)
	if e.unsaved {
		badge, tint = "Unsaved", rgb(0xffcb70)
	}
	fg, bg := black.muted, black.surface
	if active {
		fg = tint
		bg = blendColor(bg, tint, .065)
	}
	target := float32(0)
	if row.menu.Hovered() || row.load.Hovered() || e.menuIndex == index {
		target = 1
	}
	hover := row.hoverMotion.set(gtx, target, s.motion.duration(s.motion.hover), s.motion.easing)
	defer clip.UniformRRect(image.Rectangle{Max: size}.Inset(1), gtx.Dp(9)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, blendColor(bg, black.text, hover*.04))
	name := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(30)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				fillRounded(gtx, gtx.Constraints.Max, 8, blendColor(bg, fg, .12))
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return fixedIcon(gtx, newIcon(icons.ActionDescription), 17, fg)
				})
			}), gap(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				label := material.Label(s.theme, 13, row.profile.Name)
				label.Font.Weight, label.Color, label.MaxLines = font.SemiBold, black.text, 1
				return label.Layout(gtx)
			}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !active {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fillRounded(gtx, gtx.Constraints.Min, 12, blendColor(bg, tint, .12))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3, Bottom: 3, Left: 8, Right: 8}.Layout(gtx, s.configText(badge, font.SemiBold, tint))
					})
				})
			}), gap(14))
	}
	actions := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsButton(gtx, &row.load, icons.AVPlayArrow, "Load", false)
			}), gap(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsIconButton(gtx, &row.menu, icons.NavigationMoreHoriz, "Actions for "+row.profile.Name)
			}))
	}
	dims := configColumns(gtx, size.Y, name, s.configText(formatProfileTime(row.profile.Modified), font.Normal, black.muted), s.configText(formatProfileSize(row.profile.Size), font.Normal, black.muted), actions)
	progress := s.motion.presence(gtx, &row.menuMotion, e.menuIndex == index)
	if progress > 0 {
		s.configsRowMenu(gtx, index, size, progress)
	}
	return dims
}

func (s *shell) configsRenameRow(gtx layout.Context, row *configRow) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(configsRowHeight))
	gtx.Constraints = layout.Exact(size)
	return layout.Inset{Left: 14, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return fixedIcon(gtx, newIcon(icons.ActionDescription), 18, black.muted)
			}), gap(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return s.configsEditorBox(gtx, &s.configsUI.renameName, "Profile name")
			}), gap(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsButton(gtx, &row.renameSave, nil, "Rename", false)
			}), gap(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsButton(gtx, &row.renameCancel, nil, "Cancel", false)
			}))
	})
}

func (s *shell) configsDeleteRow(gtx layout.Context, row *configRow) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(configsRowHeight))
	gtx.Constraints = layout.Exact(size)
	return layout.Inset{Left: 14, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return fixedIcon(gtx, newIcon(icons.ActionDescription), 18, black.muted)
			}), gap(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return s.label(gtx, "Delete "+row.profile.Name+"?", 13, font.Medium, black.text)
				})
			}), gap(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsButton(gtx, &row.confirmDelete, nil, "Delete", true)
			}), gap(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.configsButton(gtx, &row.confirmCancel, nil, "Cancel", false)
			}))
	})
}

func (s *shell) configsRowMenu(gtx layout.Context, index int, size image.Point, progress float32) {
	row := &s.configsUI.rows[index]
	// Раскрываем панель влево от кнопки, не меняя высоту таблицы.
	pad := gtx.Dp(5)
	box := image.Pt(4*gtx.Dp(90)+2*pad, gtx.Dp(30)+2*pad)
	right := size.X - gtx.Dp(48)
	defer op.Offset(image.Pt(right-box.X, (size.Y-box.Y)/2)).Push(gtx.Ops).Pop()
	if s.configsUI.menuIndex == index {
		defer watchPopup(gtx, &s.popupContent, image.Pt(box.X+gtx.Dp(36), box.Y))
	} else {
		gtx = gtx.Disabled()
	}
	defer clip.Rect(image.Rect(box.X-int(float32(box.X)*progress), 0, box.X, box.Y)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, progress).Pop()
	fillRounded(gtx, box, 9, black.border)
	paint.FillShape(gtx.Ops, black.raised, clip.UniformRRect(image.Rectangle{Max: box}.Inset(1), gtx.Dp(8)).Op(gtx.Ops))
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(box.X-2*pad, box.Y-2*pad))
	layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.configsMenuButton(gtx, &row.save, "Save", false) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsMenuButton(gtx, &row.rename, "Rename", false)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsMenuButton(gtx, &row.export, "Export", false)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.configsMenuButton(gtx, &row.deleteButton, "Delete", true)
		}))
}

func (s *shell) configsMenuButton(gtx layout.Context, button *widget.Clickable, label string, danger bool) layout.Dimensions {
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		fg := black.text
		if danger {
			fg = rgb(0xf19a91)
		}
		size := image.Pt(gtx.Dp(90), gtx.Dp(30))
		if button.Hovered() || button.Pressed() {
			fillRounded(gtx, size, 6, black.hover)
		}
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(size)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.label(gtx, label, 12, font.Medium, fg)
			})
		})
	})
}

func formatProfileTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("02 Jan 2006, 15:04")
}

func formatProfileSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.2f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}
