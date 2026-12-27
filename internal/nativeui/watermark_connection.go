package nativeui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"bssvisuals/internal/appearance"
	"bssvisuals/internal/webui"
)

// WatermarkConnection использует действующий локальный API для всех изменений.
// Так WebUI и Gio разделяют проверку, сохранение и уведомления HUD.
type WatermarkConnection struct {
	Read        func() appearance.Watermark
	ReadLibrary func() webui.LibrarySnapshot
	URL         string
}

type watermarkLibraryImage struct {
	ID, Name, Src string
}

type watermarkLibrary struct {
	Images []watermarkLibraryImage
	Pinned string
}

var nativeSettingsClient = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c WatermarkConnection) send(method, path string, change any) (*http.Response, error) {
	if c.URL == "" {
		return nil, fmt.Errorf("Settings are unavailable")
	}
	var body io.Reader
	if change != nil {
		data, err := json.Marshal(change)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.URL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Origin", c.URL)
	req.Header.Set("Content-Type", "application/json")
	client := nativeSettingsClient
	if path == "/api/crafting/scan" {
		client = &http.Client{Timeout: 85 * time.Second, Transport: nativeSettingsClient.Transport, CheckRedirect: nativeSettingsClient.CheckRedirect}
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Could not connect to settings: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		response.Body.Close()
		return nil, fmt.Errorf("%s", strings.TrimSpace(string(message)))
	}
	return response, nil
}

func (c WatermarkConnection) request(method, path string, change any, result any) error {
	response, err := c.send(method, path, change)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if result == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(result)
}

func (c WatermarkConnection) raw(path string) ([]byte, error) {
	response, err := c.send(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return data, nil
}
