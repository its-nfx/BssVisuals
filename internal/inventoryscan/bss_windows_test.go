//go:build windows

package inventoryscan

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestBSSLabels(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 1240, 120))
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	if bssLabels(im) {
		t.Fatal("blank")
	}
	for i, mask := range [][14]uint64{honeyLabel, pollenLabel} {
		for y, row := range mask {
			for x := range 48 {
				if row&(1<<x) != 0 {
					im.Set(327+300*i+x, 35+y, image.Black.C)
				}
			}
		}
		if bssLabels(im) != (i == 1) {
			t.Fatal("need both labels", i)
		}
	}
}

func TestBSSScreenshots(t *testing.T) {
	paths := filepath.SplitList(os.Getenv("BSS_SCREENSHOTS"))
	if len(paths) == 0 {
		t.Skip("no screenshots specified")
	}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{800, 1240} {
			im := image.NewRGBA(image.Rect(0, 0, width, 120))
			draw.Draw(im, im.Bounds(), src, image.Pt(src.Bounds().Dx()/2-width/2, 0), draw.Src)
			if !bssLabels(im) {
				t.Fatal("original", path, width)
			}
			for _, x := range []int{width/2 - 240, width/2 + 60} {
				draw.Draw(im, image.Rect(x, 25, x+220, 54), image.Black, image.Point{}, draw.Src)
			}
			if !bssLabels(im) {
				t.Fatal("missing counters", path)
			}
			draw.Draw(im, image.Rect(width/2-300, 20, width/2-240, 55), image.White, image.Point{}, draw.Src)
			if bssLabels(im) {
				t.Fatal("missing Honey", path)
			}
		}
		t.Log("verified", filepath.Base(path))
	}
}
