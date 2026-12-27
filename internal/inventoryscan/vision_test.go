package inventoryscan

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestInventoryLayouts(t *testing.T) {
	p := panel{0, 99, 1}
	for _, grid := range []bool{false, true} {
		im := image.NewRGBA(image.Rect(0, 0, 350, 890))
		fill := func(x, y, w, h int, c color.RGBA) {
			draw.Draw(im, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
		}
		fill(34, 217, 121, 32, color.RGBA{223, 210, 69, 255})
		fill(163, 217, 121, 32, color.RGBA{120, 220, 180, 255})
		fill(40, 266, 15, 15, color.RGBA{72, 82, 88, 255})
		for y := 293; y < 850; y += 90 {
			if grid {
				for x := 6; x < 300; x += 75 {
					fill(x, y, 69, 69, color.RGBA{234, 238, 237, 255})
				}
			} else {
				fill(0, y, 96, 80, color.RGBA{212, 221, 218, 255})
				fill(96, y, 210, 80, color.RGBA{244, 247, 246, 255})
			}
		}
		if grid {
			if _, ok := p.gridState(im); ok {
				t.Fatal("unchecked grid must not authorize a click")
			}
			fill(46, 270, 2, 7, color.RGBA{255, 255, 255, 255})
		} else if p.bottom(im) < 800 {
			t.Fatal("list truncated at new header")
		}
		found, ok := locateOpenPanel(im)
		if !ok || found != p {
			t.Fatalf("anchor = %+v, grid=%v", found, grid)
		}
		if checked, ok := p.gridState(im); !ok || checked != grid {
			t.Fatalf("grid=%v, got %v valid=%v", grid, checked, ok)
		}
		if p.hasEggTooltip(im) {
			t.Fatal("header mistaken for tooltip")
		}
	}
}
