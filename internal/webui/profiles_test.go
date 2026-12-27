package webui

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type profileInfoResponse struct {
	Name     string `json:"name"`
	Modified int64  `json:"modified"`
	Size     int64  `json:"size"`
	Active   bool   `json:"active"`
}

func TestProfilesInfoExportImport(t *testing.T) {
	dir := t.TempDir()
	session, err := Start("", nil, 100, nil, nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	request := func(method, path, body string) (int, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, session.URL()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", session.URL())
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, data
	}
	info := func() []profileInfoResponse {
		t.Helper()
		code, body := request("GET", "/api/profiles/info", "")
		if code != http.StatusOK {
			t.Fatalf("profile info: HTTP %d %s", code, body)
		}
		var list []profileInfoResponse
		if err := json.Unmarshal(body, &list); err != nil {
			t.Fatal(err)
		}
		return list
	}
	find := func(list []profileInfoResponse, name string) (profileInfoResponse, bool) {
		for _, item := range list {
			if item.Name == name {
				return item, true
			}
		}
		return profileInfoResponse{}, false
	}

	code, body := request("POST", "/api/profiles/create", `{"name":"Farm.bssv"}`)
	if code != http.StatusNoContent {
		t.Fatalf("create profile: HTTP %d %s", code, body)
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

	code, exported := request("GET", "/api/profiles/export?name=Farm.bssv", "")
	if code != http.StatusOK {
		t.Fatalf("export profile: HTTP %d %s", code, exported)
	}
	if _, err := decodeConfig(exported); err != nil {
		t.Fatalf("exported profile is invalid: %v", err)
	}
	if code, _ := request("GET", "/api/profiles/export?name=../Farm.bssv", ""); code != http.StatusBadRequest {
		t.Fatalf("out-of-folder export: HTTP %d", code)
	}
	if code, _ := request("GET", "/api/profiles/export?name=Missing.bssv", ""); code != http.StatusNotFound {
		t.Fatalf("missing profile export: HTTP %d", code)
	}
	code, current := request("GET", "/api/profiles/export", "")
	if code != http.StatusOK {
		t.Fatalf("export current config: HTTP %d", code)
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
	payload, _ := json.Marshal(map[string]string{
		"name": "Imported.bssv",
		"data": base64.StdEncoding.EncodeToString(importedData),
	})
	code, body = request("POST", "/api/profiles/import", string(payload))
	if code != http.StatusNoContent {
		t.Fatalf("import profile: HTTP %d %s", code, body)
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
	if code, _ := request("POST", "/api/profiles/import", string(payload)); code != http.StatusConflict {
		t.Fatalf("duplicate import: HTTP %d", code)
	}
	invalidPayload, _ := json.Marshal(map[string]string{
		"name": "Broken.bssv",
		"data": base64.StdEncoding.EncodeToString([]byte("not json")),
	})
	if code, _ := request("POST", "/api/profiles/import", string(invalidPayload)); code != http.StatusBadRequest {
		t.Fatalf("invalid import: HTTP %d", code)
	}
	traversalPayload, _ := json.Marshal(map[string]string{
		"name": "../Broken.bssv",
		"data": base64.StdEncoding.EncodeToString(importedData),
	})
	if code, _ := request("POST", "/api/profiles/import", string(traversalPayload)); code != http.StatusBadRequest {
		t.Fatalf("out-of-folder import: HTTP %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "Profiles", "Broken.bssv")); !os.IsNotExist(err) {
		t.Fatalf("invalid import created a file: %v", err)
	}
}
