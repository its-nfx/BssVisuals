package webui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"testing"
	"time"
)

func TestProfilesInfoExportImport(t *testing.T) {
	dir := t.TempDir()
	session, err := Start("", 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	info := func() []ProfileInfo {
		t.Helper()
		list, err := session.Profiles()
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	find := func(list []ProfileInfo, name string) (ProfileInfo, bool) {
		for _, item := range list {
			if item.Name == name {
				return item, true
			}
		}
		return ProfileInfo{}, false
	}

	if err := session.EditProfile("create", "Farm.bssv", ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	list := info()
	defaultItem, ok := find(list, defaultProfileName)
	if !ok || !defaultItem.Active || defaultItem.Size <= 0 || defaultItem.Modified <= 0 {
		t.Fatalf("default profile info = %+v, ok=%v, list=%+v", defaultItem, ok, list)
	}
	farmItem, ok := find(list, "Farm.bssv")
	if !ok || farmItem.Active || farmItem.Modified < defaultItem.Modified || farmItem.Size <= 0 {
		t.Fatalf("farm profile info = %+v, ok=%v, list=%+v", farmItem, ok, list)
	}

	exported, err := session.ExportProfile("Farm.bssv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeConfig(exported); err != nil {
		t.Fatalf("exported profile is invalid: %v", err)
	}
	for _, name := range []string{"../Farm.bssv", "Missing.bssv"} {
		if _, err := session.ExportProfile(name); err == nil {
			t.Errorf("accepted invalid export %s", name)
		}
	}
	current, err := session.ExportProfile("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeConfig(current); err != nil {
		t.Fatalf("exported current config is invalid: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(exported, &doc); err != nil {
		t.Fatal(err)
	}
	doc["text"] = "Imported profile"
	importedData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.ImportProfile("Imported.bssv", importedData); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "Profiles", "Imported.bssv"))
	if err != nil || string(got) != string(importedData) {
		t.Fatalf("imported file = %s, err=%v", got, err)
	}
	if session.ProfileName() != defaultProfileName {
		t.Fatalf("import changed active profile to %s", session.ProfileName())
	}
	importedItem, ok := find(info(), "Imported.bssv")
	if !ok || importedItem.Active || importedItem.Size != int64(len(importedData)) {
		t.Fatalf("imported profile info = %+v, ok=%v", importedItem, ok)
	}
	for name, data := range map[string][]byte{"Imported.bssv": importedData, "Broken.bssv": []byte("not json"), "../Broken.bssv": importedData} {
		if err := session.ImportProfile(name, data); err == nil {
			t.Errorf("accepted invalid import %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Profiles", "Broken.bssv")); !os.IsNotExist(err) {
		t.Fatalf("invalid import created a file: %v", err)
	}
}
