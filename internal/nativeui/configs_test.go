package nativeui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"bssvisuals/internal/webui"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestConfigColumnsMeasureTextAtNaturalHeight(t *testing.T) {
	for _, width := range []int{668, 808} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, 54))}
		cell := func(gtx layout.Context) layout.Dimensions {
			if gtx.Constraints.Min.Y != 0 {
				t.Fatal("text forced to full row height")
			}
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 16)}
		}
		if got := configColumns(gtx, 54, cell, cell, cell, cell); got.Size != image.Pt(width, 54) {
			t.Fatal(got.Size)
		}
	}
}

func TestConfigsTabOrder(t *testing.T) {
	s := newShell(nil)
	want := []string{"Overview", "Visuals", "Tools", "Configs", "Misc"}
	if len(s.tabs) != len(want) {
		t.Fatalf("tabs = %d, want %d", len(s.tabs), len(want))
	}
	for i, name := range want {
		if s.tabs[i].name != name {
			t.Fatalf("tab %d = %q, want %q", i, s.tabs[i].name, name)
		}
	}
	if len(s.sections[3]) != 1 || s.sections[3][0].id != "config" || s.sections[3][0].title != "Configs" {
		t.Fatalf("Configs sections = %+v", s.sections[3])
	}
}

func TestConfigsEditorSharedProfiles(t *testing.T) {
	dir := t.TempDir()
	settings, err := webui.Start("", 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer settings.Close()
	s := newShell(nil)
	s.watermarkUI.connection = WatermarkConnection{Session: settings, Read: settings.Watermark, URL: settings.URL()}
	s.selectTab(3)
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Now: time.Unix(100, 0),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1040, 620)),
	}
	frame := func() {
		ops.Reset()
		s.update(gtx)
		s.layout(gtx)
	}
	e := &s.configsUI
	s.overviewUI.info.ProfileName = settings.ProfileName
	frame()
	if len(e.rows) != 1 || e.rows[0].profile.Name != "Default.bssv" || !e.rows[0].profile.Active {
		t.Fatalf("initial profile rows = %+v", e.rows)
	}
	row := func(name string) *configRow {
		t.Helper()
		for i := range e.rows {
			if e.rows[i].profile.Name == name {
				return &e.rows[i]
			}
		}
		return nil
	}

	s.overviewUI.info.ProfileName = func() string { return "Current.bssv" }
	gtx.Now = gtx.Now.Add(time.Second)
	frame()
	if !e.unsaved {
		t.Fatal("edited profile should be marked Unsaved")
	}
	s.overviewUI.info.ProfileName = settings.ProfileName
	gtx.Now = gtx.Now.Add(time.Second)
	frame()
	if e.unsaved {
		t.Fatal("matching profile should be marked Active")
	}
	e.newButton.Click()
	frame()
	if !e.newOpen {
		t.Fatal("New profile form did not open")
	}
	e.newName.SetText("Farm")
	e.createButton.Click()
	frame()
	if r := row("Farm.bssv"); r == nil || r.profile.Active {
		t.Fatalf("created profile rows = %+v", e.rows)
	}
	if settings.ProfileName() != "Default.bssv" {
		t.Fatalf("active profile = %q, want Default.bssv", settings.ProfileName())
	}
	if e.newOpen || e.newName.Text() != "" {
		t.Fatal("New profile form did not close after create")
	}

	r := row("Default.bssv")
	if r == nil {
		t.Fatal("Default profile disappeared")
	}
	r.load.Click()
	frame()
	if settings.ProfileName() != "Default.bssv" || !row("Default.bssv").profile.Active {
		t.Fatalf("loaded profile = %q, rows = %+v", settings.ProfileName(), e.rows)
	}

	r = row("Farm.bssv")
	r.menu.Click()
	frame()
	if e.menuIndex != e.indexOf("Farm.bssv") {
		t.Fatalf("menu index = %d", e.menuIndex)
	}
	r.rename.Click()
	frame()
	if e.indexOf(e.renameName.Text()+".bssv") < 0 {
		t.Fatalf("rename editor = %q", e.renameName.Text())
	}
	e.renameName.SetText("Red.bssv")
	r.renameSave.Click()
	frame()
	if row("Farm.bssv") != nil || row("Red.bssv") == nil {
		t.Fatalf("renamed rows = %+v", e.rows)
	}

	r = row("Red.bssv")
	r.load.Click()
	frame()
	r = row("Red.bssv")
	if !r.profile.Active || e.indexOf("Red.bssv") != 0 {
		t.Fatal("loaded profile must be first")
	}
	before := settings.Watermark()
	r.menu.Click()
	frame()
	r.deleteButton.Click()
	frame()
	if e.deleteIndex != e.indexOf("Red.bssv") {
		t.Fatalf("delete confirm index = %d", e.deleteIndex)
	}
	r.confirmDelete.Click()
	frame()
	if settings.ProfileName() != "Current.bssv" || !reflect.DeepEqual(settings.Watermark(), before) {
		t.Fatal("deleting an active profile must keep the current HUD")
	}
	if row("Red.bssv") != nil {
		t.Fatalf("deleted profile remains: %+v", e.rows)
	}
	if _, err := os.Stat(filepath.Join(dir, "Profiles", "Red.bssv")); !os.IsNotExist(err) {
		t.Fatalf("deleted profile file remains: %v", err)
	}

	e.newButton.Click()
	frame()
	e.newName.SetText("main.bssv")
	e.createButton.Click()
	frame()
	e.newButton.Click()
	frame()
	e.newName.SetText("nFix.bssv")
	e.createButton.Click()
	frame()
	if len(e.visibleRows()) != 3 {
		t.Fatalf("visible rows = %d, want 3", len(e.visibleRows()))
	}
	e.search.SetText("main")
	frame()
	if visible := e.visibleRows(); len(visible) != 1 || visible[0].profile.Name != "main.bssv" {
		t.Fatalf("search rows = %+v", visible)
	}
	e.search.SetText("")
	frame()
	if len(e.visibleRows()) != 3 {
		t.Fatalf("cleared search rows = %d", len(e.visibleRows()))
	}
}

func TestConfigsImportExport(t *testing.T) {
	dir := t.TempDir()
	settings, err := webui.Start("", 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer settings.Close()
	Dir := t.TempDir()
	source := filepath.Join(Dir, "External.bssv")
	data, err := os.ReadFile(filepath.Join(dir, "Profiles", "Default.bssv"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["text"] = "External profile"
	external, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, external, 0600); err != nil {
		t.Fatal(err)
	}

	s := newShell(nil)
	s.watermarkUI.connection = WatermarkConnection{Session: settings, Read: settings.Watermark, URL: settings.URL()}
	s.selectTab(3)
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Now: time.Unix(100, 0),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1040, 620)),
	}
	frame := func() {
		ops.Reset()
		s.update(gtx)
		s.layout(gtx)
	}
	invalidated := make(chan struct{}, 2)
	e := &s.configsUI
	s.configsUI.invalidate = func() {
		select {
		case invalidated <- struct{}{}:
		default:
		}
	}
	waitInvalidate := func() {
		t.Helper()
		select {
		case <-invalidated:
		case <-time.After(time.Second):
			t.Fatal("dialog did not finish")
		}
		frame()
	}
	frame()
	s.configsUI.chooseImport = func() (string, error) { return source, nil }
	s.configsUI.importButton.Click()
	frame()
	waitInvalidate()
	if e.indexOf("External.bssv") < 0 {
		t.Fatalf("imported profile missing: %+v status=%q", e.rows, e.status)
	}
	if settings.ProfileName() == "External.bssv" {
		t.Fatal("import must not load the profile")
	}

	exported := filepath.Join(Dir, "Export.bssv")
	gotDefault := ""
	s.configsUI.chooseExport = func(name string) (string, error) {
		gotDefault = name
		return exported, nil
	}
	s.configsUI.exportButton.Click()
	frame()
	waitInvalidate()
	if gotDefault != "Default.bssv" {
		t.Fatalf("export default name = %q, want Default.bssv", gotDefault)
	}
	out, err := os.ReadFile(exported)
	if err != nil || !strings.Contains(string(out), `"text"`) {
		t.Fatalf("exported file: %v %q", err, out)
	}
	doc, err = webuiDecode(out)
	if err != nil || doc["version"] != float64(1) || !strings.Contains(string(out), `"text"`) {
		t.Fatalf("exported profile invalid: %v %q", err, out)
	}
}

func webuiDecode(data []byte) (map[string]any, error) {
	var doc map[string]any
	err := json.Unmarshal(data, &doc)
	return doc, err
}
