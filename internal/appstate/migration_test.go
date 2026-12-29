package appstate

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeBssVisuals(t *testing.T) {
	parent := t.TempDir()
	old := filepath.Join(parent, "BssVisuals")
	seed := New(100, nil, nil, "", nil).snapshotConfig()
	seed.Text = "BssVisuals"
	profile, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	seed.ActiveProfile = "Farm.bssv"
	seed.AutoSync = new(false)
	current, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"Current.bssv":             current,
		"Current.json":             []byte("obsolete"),
		"Profiles/Farm.bssv":       profile,
		"library/index.json":       []byte(`{"images":[],"nextImageId":0}`),
		"library/custom-1.bin":     []byte("old image"),
		"Usage.json":               []byte(`{"tools/crafting":7}`),
		"CraftingInventory.json":   []byte(`{"coconut":5}`),
		"CraftingScanLogs/old.log": []byte("legacy"),
	}
	for name, data := range files {
		path := filepath.Join(old, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	dir, err := PrepareUserConfigDir(parent)
	if err != nil || dir != filepath.Join(parent, "BssFlow") {
		t.Fatal(dir, err)
	}
	s := New(100, nil, nil, dir, nil)
	if s.ProfileName() != "Farm.bssf" || s.Watermark().Text != "BssFlow" || s.AutoSync() || s.UsageCounts()["tools/crafting"] != 7 {
		t.Fatalf("incorrect settings after upgrade: %s", s.ProfileName())
	}
	check := func(root, key string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(root, key))
		if err != nil || !bytes.Equal(got, files[key]) {
			t.Fatalf("%s changed or missing: %v", key, err)
		}
	}
	for name := range files {
		check(old, name)
	}
	for _, name := range []string{"library/index.json", "library/custom-1.bin", "CraftingInventory.json", "Usage.json"} {
		check(dir, name)
	}
	for _, name := range []string{"CraftingScanLogs", "Current.bssv", "Current.json", "Profiles/Farm.bssv"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s", name)
		}
	}
	if err := s.EditProfile("delete", "Farm.bssf", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareUserConfigDir(parent); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Profiles", "Farm.bssf")); !os.IsNotExist(err) {
		t.Fatal("deleted profile restored on restart")
	}
	custom := bytes.Replace(profile, []byte("BssVisuals"), []byte("My hive"), 1)
	if err := s.ImportProfile("Mine.BSSV", custom); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadProfile("Mine.bssf"); err != nil || s.Watermark().Text != "My hive" {
		t.Fatal("legacy custom text", err)
	}
}
