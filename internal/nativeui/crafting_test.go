package nativeui

import (
	"context"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/appstate"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestReviewKeepsUnreadFirst(t *testing.T) {
	var e craftEditor
	e.init()
	first := e.materials[0]
	e.reviewScan(scanResult{counts: map[string]int64{first.id: 0}})
	if e.unread != len(e.materials)-1 || e.review[e.unread] != first || first.input.Text() != "0" {
		t.Fatal("zero must count as scanned")
	}
	e.review[0].input.SetText("7")
	if counts, err := e.draft(); err != nil || counts[e.materials[1].id] != 7 || len(counts) != 2 {
		t.Fatal(counts, err)
	}
	e.open("Inventory", nil, "")
	if e.review != nil || e.unread != 0 {
		t.Fatal("manual edit retained scan order")
	}
}

func TestCraftingRecipeIcons(t *testing.T) {
	var e craftEditor
	e.init()
	for _, recipe := range e.recipes {
		if e.icon(recipe.id).Src.Size().X == 0 {
			t.Errorf("missing or unreadable icon for %s", recipe.id)
		}
	}
}

func TestCraftingNativeWorkflow(t *testing.T) {
	session := appstate.New(100, nil, nil, t.TempDir(), nil)

	session.SetInventoryScanner(func(context.Context) (map[string]int64, error) {
		return map[string]int64{"coconut": 210}, errors.New("partial")
	})
	s := newShell(nil)
	s.motion.enabled = false
	c := session
	s.watermarkUI.connection = c
	s.overviewUI.info.InventorySaved = session.InventorySavedAt
	if err := c.SaveInventory(map[string]int64{"turpentine": 1}); err != nil {
		t.Fatal(err)
	}
	s.selectTab(2)
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(900, 620))}
	frame := func() { ops.Reset(); gtx.Now = gtx.Now.Add(time.Second); s.update(gtx); s.layout(gtx) }
	e := &s.craftUI
	frame()
	if e.selected != "" || len(e.recipes) != 43 || len(e.materials) != 39 || e.saved["turpentine"] != 1 {
		t.Fatal(e.selected, len(e.recipes), len(e.materials), e.saved, e.status)
	}
	e.scan.Click()
	frame()
	if e.pending != nil {
		t.Fatal("scan without Sync")
	}
	e.picker.Click()
	frame()
	for _, r := range e.recipes {
		if r.id == "coconut_canister" {
			r.click.Click()
		}
	}
	frame()
	e.sample.Click()
	frame()
	if e.result.RecipeID != "coconut_canister" || !e.example {
		t.Fatal(e.status, e.modal)
	}
	e.plus.Click()
	frame()
	if e.result.Quantity != 2 {
		t.Fatal(e.result.Quantity)
	}
	e.sample.Click()
	frame()
	s.overviewUI.info.ReadRobloxSync = func() appearance.RobloxSyncState { return appearance.RobloxSyncState{Status: appearance.SyncActive} }
	scan := func() {
		e.scan.Click()
		frame()
		deadline := time.Now().Add(4 * time.Second)
		for e.pending != nil && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			frame()
		}
		counts, err := e.draft()
		if e.modal != "Inventory" || !strings.Contains(e.note, "Partial") || err != nil || len(counts) != 1 || counts["coconut"] != 210 {
			t.Fatal(e.status, e.modal, e.note, counts, err)
		}
	}
	scan()
	e.cancel.Click()
	frame()
	if e.saved["turpentine"] != 1 {
		t.Fatal("cancel replaced inventory")
	}
	scan()
	for _, item := range e.materials {
		if item.id == "coconut" {
			item.input.SetText("213")
		}
	}
	e.apply.Click()
	frame()
	frame()

	if saved, err := c.Inventory(); err != nil || len(saved) != 1 || saved["coconut"] != 213 || len(e.saved) != 1 {
		t.Fatal(saved, e.saved, err, e.validation)
	}
}

func TestCraftingExcludeToggle(t *testing.T) {
	s := newShell(nil)
	s.motion = defaultMotionChoice()
	s.selectTab(2)
	e := &s.craftUI
	e.init()
	e.selected = "purple_potion"
	e.calculate()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(360, 2000)}}
	frame := func() int { ops.Reset(); s.updateCraft(gtx); return s.craftTree(gtx).Size.Y }
	before := frame()
	b := e.branches["/blue_extract"]
	if b == nil {
		t.Fatal("missing Blue Extract")
	}
	b.exclude.Click()
	after := frame()
	if s.motion.presence(gtx, &e.resultMotion, true) != 1 {
		t.Fatal("Exclude animated the result")
	}
	if !e.result.Ingredients[2].Excluded || len(e.result.Ingredients[2].Children) != 0 || after >= before {
		t.Fatalf("exclude failed: %d -> %d", before, after)
	}
	e.plus.Click()
	frame()
	if !e.result.Ingredients[2].Excluded || e.result.Ingredients[2].Missing != 6 {
		t.Fatal("amount change lost exclusion")
	}
	b.motion = tween{initialized: true}
	b.exclude.Click()
	restored := frame()
	if s.motion.presence(gtx, &e.resultMotion, true) != 1 {
		t.Fatal("Include animated the result")
	}
	if restored != before || len(e.result.Ingredients[2].Children) != 2 {
		t.Fatal("include failed", restored)
	}
	t.Logf("Ingredients at 360 dp: %d -> %d -> %d dp", before, after, restored)
	b.exclude.Click()
	frame()
	e.picker.Click()
	frame()
	for _, recipe := range e.recipes {
		if recipe.id == "coconut_canister" {
			recipe.click.Click()
		}
	}
	frame()
	if e.selected != "coconut_canister" || len(e.excluded) != 0 {
		t.Fatal("recipe change retained exclusions")
	}
}
