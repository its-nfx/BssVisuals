package appstate

import (
	"encoding/base64"

	"fmt"

	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
)

const (
	maxImageBytes    = 512 << 10
	maxLibraryImages = 16
)

func supportedImage(mime string) bool {
	return mime == "image/png" || mime == "image/jpeg" || mime == "image/webp" || mime == "image/gif"
}

type LibraryImage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Src  string `json:"src"`
}

// LibrarySnapshot — снимок общей библиотеки для Gio.
type LibrarySnapshot struct {
	Images  []LibraryImage `json:"images"`
	Pinned  string         `json:"pinned"`
	Sticker string         `json:"sticker"`
}

func (s *Session) LibrarySnapshot() LibrarySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LibrarySnapshot{slices.Clone(s.images), s.pinnedImage, s.watermark.Sticker}
}

func (s *Session) initLibrary(builtins map[string]string) {
	s.defaultSticker = builtins["Photon Bee"]
	for name, src := range builtins {
		s.images = append(s.images, LibraryImage{ID: name, Name: name, Src: src})
	}
	sort.Slice(s.images, func(i, j int) bool { return s.images[i].Name < s.images[j].Name })
	if err := s.loadConfig(); err != nil {
		fmt.Printf("  [appstate] configuration unavailable, changes apply to this session: %v\n", err)
		s.configDir = ""
	}
	s.chooseSticker()
}
func (s *Session) UploadImage(name, src string) error {
	if src == "" {
		return fmt.Errorf("Missing image data")
	}
	return s.updateImage("", name, src)
}
func (s *Session) PinImage(id string) error { return s.updateImage(id, "", "") }
func (s *Session) updateImage(id, name, src string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousImages, previousPinned, previousSticker, previousID :=
		slices.Clone(s.images), s.pinnedImage, s.watermark.Sticker, s.nextImageID
	var uploadedPath string
	uploading := src != ""
	if uploading {
		header, encoded, _ := strings.Cut(src, ",")
		data, err := base64.StdEncoding.DecodeString(encoded)
		mime := http.DetectContentType(data)
		name = strings.TrimSpace(name)
		if err != nil || len(data) > maxImageBytes || len(s.images) >= maxLibraryImages || name == "" || len(name) > 160 ||
			header != "data:"+mime+";base64" || !supportedImage(mime) {
			return fmt.Errorf("Choose a PNG, JPEG, WebP or GIF up to 512 KB. The library holds up to 16 images.")
		}
		id := fmt.Sprintf("custom-%d", s.nextImageID+1)
		if s.configDir != "" {
			uploadedPath = s.imagePath(id)
			if err := writeConfigFile(uploadedPath, data); err != nil {
				return configError(err)
			}
		}
		s.nextImageID++
		s.images = append(s.images, LibraryImage{ID: id, Name: name, Src: src})
	} else {
		if !slices.ContainsFunc(s.images, func(item LibraryImage) bool { return item.ID == id }) {
			return fmt.Errorf("Image not found")
		}
		s.pinnedImage = id
	}
	s.chooseSticker()
	save := s.saveConfig
	if uploading {
		save = s.saveLibraryIndex
	}
	if err := save(); err != nil {
		s.images, s.pinnedImage, s.watermark.Sticker, s.nextImageID = previousImages, previousPinned, previousSticker, previousID
		if uploadedPath != "" {
			os.Remove(uploadedPath)
		}
		return configError(err)
	}
	s.notifyHUD()
	return nil
}
func (s *Session) DeleteImage(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := slices.IndexFunc(s.images, func(item LibraryImage) bool { return item.ID == id })
	if index < 0 {
		return fmt.Errorf("Image not found")
	}
	previousImages, previousPinned, previousSticker := slices.Clone(s.images), s.pinnedImage, s.watermark.Sticker
	if s.pinnedImage == id {
		s.pinnedImage = ""
	}
	s.images = slices.Delete(s.images, index, index+1)
	if len(s.images) == 0 {
		s.watermark.Sticker = ""
	}
	s.chooseSticker()
	if err := s.saveLibraryIndex(); err != nil {
		s.images, s.pinnedImage, s.watermark.Sticker = previousImages, previousPinned, previousSticker
		return configError(err)
	}
	if s.pinnedImage != previousPinned {
		if err := s.saveConfig(); err != nil {
			s.images, s.pinnedImage, s.watermark.Sticker = previousImages, previousPinned, previousSticker
			if rollbackErr := s.saveLibraryIndex(); rollbackErr != nil {
				fmt.Printf("  [appstate] could not restore library index: %v\n", rollbackErr)
			}
			return configError(err)
		}
	}

	if s.configDir != "" && strings.HasPrefix(id, "custom-") {
		if err := os.Remove(s.imagePath(id)); err != nil && !os.IsNotExist(err) {
			fmt.Printf("  [appstate] could not remove library file: %v\n", err)
		}
	}
	s.notifyHUD()
	return nil
}

func (s *Session) chooseSticker() {
	s.watermark.Sticker = ""
	for _, item := range s.images {
		if s.pinnedImage == item.ID {
			s.watermark.Sticker = item.Src
			return
		}
	}
	s.pinnedImage = ""
	if s.defaultSticker != "" {
		s.pinnedImage = "Photon Bee"
		s.watermark.Sticker = s.defaultSticker
	}
}
