package nativeui

import (
	"bytes"
	"context"
	"fmt"

	"sort"
	"strconv"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/appstate"
	"bssvisuals/internal/crafting"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"golang.org/x/image/webp"
)

type craftItem struct {
	id, name, category string
	click              widget.Clickable
	input              widget.Editor
}
type craftBranch struct {
	exclude   widget.Clickable
	click     widget.Clickable
	collapsed bool
	motion    tween
}
type scanResult struct {
	counts  map[string]int64
	partial bool
	err     error
}
type craftEditor struct {
	excluded                                                     map[string]bool
	wheel                                                        wheelMotion
	review                                                       []*craftItem
	unread                                                       int
	dialogMotion, resultMotion                                   tween
	allBase                                                      bool
	baseToggle                                                   widget.Clickable
	nextCheck                                                    time.Time
	active, example, synced                                      bool
	selected, modal, status, note, validation                    string
	recipes, materials                                           []*craftItem
	saved                                                        map[string]int64
	result                                                       crafting.Calculation
	branches                                                     map[string]*craftBranch
	icons                                                        map[string]widget.Image
	amount, search                                               widget.Editor
	picker, minus, plus, scan, logs, view, sample, apply, cancel widget.Clickable
	list                                                         widget.List
	pending                                                      chan scanResult
	lastSaved                                                    time.Time
}

func (e *craftEditor) init() {
	if e.icons != nil {
		return
	}
	e.icons = make(map[string]widget.Image)
	e.amount.SingleLine = true
	e.amount.Filter = "0123456789"
	e.amount.MaxLen = 4
	e.amount.SetText("1")
	e.search.SingleLine = true
	e.list.Axis = layout.Vertical
	recipes, err := crafting.Recipes()
	if err != nil {
		e.status = err.Error()
		return
	}
	materials := map[string]bool{}
	for _, r := range recipes {
		e.recipes = append(e.recipes, &craftItem{id: r.ID, name: r.Name, category: r.Category})
		for _, i := range r.Ingredients {
			materials[i.Item] = true
		}
	}
	for id := range materials {
		item := &craftItem{id: id, name: crafting.ItemName(id)}
		item.input.SingleLine = true
		item.input.Filter = "0123456789"
		item.input.MaxLen = 16
		e.materials = append(e.materials, item)
	}
	sort.Slice(e.materials, func(i, j int) bool { return e.materials[i].name < e.materials[j].name })
}

func (e *craftEditor) icon(id string) widget.Image {
	if img, ok := e.icons[id]; ok {
		return img
	}
	var img widget.Image
	if data, ok := crafting.Icon(id); ok {
		if src, err := webp.Decode(bytes.NewReader(data)); err == nil {
			img = widget.Image{Src: paint.NewImageOp(src), Fit: widget.Contain, Position: layout.Center}
		}
	}
	e.icons[id] = img
	return img
}

func (e *craftEditor) calculate() {
	e.resultMotion = tween{initialized: true}
	e.status = ""
	e.result = crafting.Calculation{}
	if e.selected == "" {
		return
	}
	n, _ := strconv.ParseInt(e.amount.Text(), 10, 64)
	counts := e.saved
	if e.example {
		counts = crafting.ExampleInventory()
	}
	result, err := crafting.CalculateWithExclusions(e.selected, n, counts, e.excluded)
	if err != nil {
		e.status = err.Error()
		return
	}
	e.result = result
	e.status = ""
}
func (e *craftEditor) open(mode string, counts map[string]int64, note string) {
	e.dialogMotion = tween{initialized: true}
	e.review = nil
	e.unread = 0
	e.modal, e.note, e.validation = mode, note, ""
	e.search.SetText("")
	e.list.Position = layout.Position{}
	e.wheel = wheelMotion{}
	if mode == "Inventory" {
		for _, item := range e.materials {
			value := ""
			if n, ok := counts[item.id]; ok {
				value = strconv.FormatInt(n, 10)
			}
			item.input.SetText(value)
		}
	}
}

func (e *craftEditor) reviewScan(result scanResult) {
	note := fmt.Sprintf("%d counts read. Apply replaces the saved inventory.", len(result.counts))
	if result.partial {
		note = "Partial scan. " + note
	}
	e.open("Inventory", result.counts, note)
	// Порядок фиксируем один раз, чтобы ввод числа не перемещал строку.
	for _, item := range e.materials {
		if _, ok := result.counts[item.id]; !ok {
			e.review = append(e.review, item)
		}
	}
	e.unread = len(e.review)
	for _, item := range e.materials {
		if _, ok := result.counts[item.id]; ok {
			e.review = append(e.review, item)
		}
	}
}

func (e *craftEditor) draft() (map[string]int64, error) {
	counts := map[string]int64{}
	for _, item := range e.materials {
		if item.input.Text() == "" {
			continue
		}
		n, err := strconv.ParseInt(item.input.Text(), 10, 64)
		if err != nil || n < 0 || n > 9007199254740991 {
			return nil, fmt.Errorf("Invalid count for %s", item.name)
		}
		counts[item.id] = n
	}
	return counts, nil
}

func (e *craftEditor) startScan(c *appstate.Session) {
	if !e.synced || e.pending != nil || c == nil {
		return
	}
	ch := make(chan scanResult, 1)
	e.pending = ch
	e.status = "Scanning… Keep Roblox in front and do not move the mouse. Press Esc to stop."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
		defer cancel()
		counts, err := c.ScanInventory(ctx)
		result := scanResult{counts: counts, err: err}
		if err != nil && len(counts) > 0 {
			result.partial = true
			result.err = nil
		}
		ch <- result
	}()
}
func (s *shell) updateCraft(gtx layout.Context) {
	e := &s.craftUI
	e.init()
	c := s.watermarkUI.connection
	info := s.overviewUI.info
	if info.ReadRobloxSync != nil {
		e.synced = info.ReadRobloxSync().Status == appearance.SyncActive
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(500 * time.Millisecond)})
	if e.pending != nil {
		select {
		case result := <-e.pending:
			e.pending = nil
			if result.err != nil {
				e.status = result.err.Error()
				return
			}
			e.status = ""
			e.reviewScan(result)
		default:
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
		}
		return
	}
	if e.modal != "" {
		if e.cancel.Clicked(gtx) {
			e.modal = ""
			gtx.Execute(key.FocusCmd{})
			return
		}
		for {
			if _, ok := e.search.Update(gtx); !ok {
				break
			}
			e.list.Position = layout.Position{}
			e.wheel = wheelMotion{}
		}
		if e.modal == "Inventory" {
			for _, item := range e.materials {
				for {
					if _, ok := item.input.Update(gtx); !ok {
						break
					}
				}
			}
			if e.apply.Clicked(gtx) {
				counts, err := e.draft()
				if err == nil {
					err = c.SaveInventory(counts)
				}
				if err != nil {
					e.validation = err.Error()
					return
				}
				e.saved, e.example, e.modal = counts, false, ""
				e.lastSaved = gtx.Now
				e.calculate()
				gtx.Execute(key.FocusCmd{})
			}
		} else {
			for _, r := range e.recipes {
				if r.click.Clicked(gtx) {
					if r.id != e.selected {
						e.excluded = nil
					}
					e.selected, e.modal = r.id, ""
					e.branches = map[string]*craftBranch{}
					e.calculate()
					gtx.Execute(key.FocusCmd{})
					break
				}
			}
		}
		return
	}
	if !e.active || !gtx.Now.Before(e.nextCheck) {
		e.nextCheck = gtx.Now.Add(time.Second)
		stamp := e.lastSaved
		if info.InventorySaved != nil {
			stamp = info.InventorySaved()
		}
		if !e.active || !stamp.Equal(e.lastSaved) {
			e.active = true
			// Декодирование в старую карту оставило бы предметы другого аккаунта.
			if fresh, err := c.Inventory(); err == nil {
				e.saved = fresh
				e.lastSaved = stamp
				e.calculate()
			} else {
				e.status = err.Error()
			}
		}
	}
	if e.scan.Clicked(gtx) {
		e.startScan(c)
		return
	}
	if e.logs.Clicked(gtx) {
		if err := c.OpenScanLogs(); err != nil {
			e.status = err.Error()
		}
	}
	if e.picker.Clicked(gtx) {
		e.open("Select recipe", nil, "")
		gtx.Execute(key.FocusCmd{Tag: &e.search})
	}
	if e.view.Clicked(gtx) {
		if e.example {
			e.open("Example inventory", nil, "")
			return
		}
		e.open("Inventory", e.saved, "Edit saved counts. Leave unknown items blank.")
	}
	if e.baseToggle.Clicked(gtx) {
		e.resultMotion = tween{initialized: true}
		e.allBase = !e.allBase
	}
	if e.sample.Clicked(gtx) {
		e.example = !e.example
		e.calculate()
	}
	for {
		if _, ok := e.amount.Update(gtx); !ok {
			break
		}
		e.calculate()
	}
	delta := 0
	if e.plus.Clicked(gtx) {
		delta++
	}
	if e.minus.Clicked(gtx) {
		delta--
	}
	if delta != 0 {
		n, _ := strconv.Atoi(e.amount.Text())
		e.amount.SetText(strconv.Itoa(max(1, min(9999, n+delta))))
		e.calculate()
	}
	for path, b := range e.branches {
		if b.exclude.Clicked(gtx) {
			if e.excluded == nil {
				e.excluded = make(map[string]bool)
			}
			if e.excluded[path] {
				delete(e.excluded, path)
			} else {
				e.excluded[path] = true
			}
			b.collapsed = false
			e.calculate()
			// Include и Exclude сразу показывают итоговое состояние ветки и расчёта.
			b.motion = tween{}
			e.resultMotion = tween{}
			return
		}
		if b.click.Clicked(gtx) {
			b.collapsed = !b.collapsed
		}
	}
}
