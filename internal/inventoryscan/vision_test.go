package inventoryscan

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestBrightTrackIsNotThumb(t *testing.T) {
	p := panel{0, 99, 1}
	im := image.NewRGBA(image.Rect(0, 0, 335, 899))
	draw.Draw(im, image.Rect(0, 293, 98, 887), image.NewUniform(color.RGBA{212, 221, 218, 255}), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(98, 293, 306, 887), image.NewUniform(color.RGBA{234, 238, 237, 255}), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(308, 596, 320, 887), image.NewUniform(color.RGBA{201, 201, 207, 255}), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(308, 176, 320, 245), image.NewUniform(color.RGBA{221, 220, 224, 255}), image.Point{}, draw.Src)
	if a, b, ok := p.thumb(im); !ok || a != 176 || b != 245 {
		t.Fatal(a, b, ok)
	}
}

func TestToolbarWhenEggBlendsIntoWhite(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 350, 410))
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	if _, ok := locateByToolbar(im); ok {
		t.Fatal("blank white screen")
	}
	gray := image.NewUniform(color.Gray{Y: 130})
	draw.Draw(im, image.Rect(90, 95, 195, 170), gray, image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(121, 111, 159, 150), image.White, image.Point{}, draw.Src)
	if _, ok := locateByToolbar(im); ok {
		t.Fatal("plain square")
	}
	for _, rect := range []image.Rectangle{image.Rect(129, 119, 135, 132), image.Rect(145, 119, 151, 132), image.Rect(132, 137, 138, 142), image.Rect(142, 137, 147, 142), image.Rect(137, 141, 143, 145)} {
		draw.Draw(im, rect, gray, image.Point{}, draw.Src)
	}
	if p, ok := locateByToolbar(im); !ok || !p.point(30, 27).In(image.Rect(20, 120, 38, 141)) {
		t.Fatal(p)
	}
}

func TestInventoryEggOnBrightBackground(t *testing.T) {
	var tmpl templates
	if err := json.Unmarshal(templateData, &tmpl); err != nil {
		t.Fatal(err)
	}
	im := image.NewRGBA(image.Rect(0, 0, 350, 400))
	for _, bg := range []color.RGBA{{185, 209, 215, 255}, {235, 235, 235, 255}, {30, 50, 20, 255}} {
		draw.Draw(im, im.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
		if p, ok := locatePanel(im, tmpl); ok {
			t.Fatalf("blank %v matched %+v", bg, p)
		}
		for y, row := range tmpl.Egg {
			for x, v := range row {
				if v == 1 {
					q := image.Pt(3+2*x, 105+2*y)
					draw.Draw(im, image.Rectangle{Min: q, Max: q.Add(image.Pt(2, 2))}, image.White, image.Point{}, draw.Src)
				}
			}
		}
		p, ok := locatePanel(im, tmpl)
		if !ok || !p.point(28, 27).In(image.Rect(23, 127, 34, 138)) {
			t.Fatalf("egg on %v: %+v", bg, p)
		}
	}
}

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
