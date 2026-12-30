package appearance

import (
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"time"
)

const (
	NoticeWidth    = 256
	NoticeHeight   = 60
	NoticeDuration = 3 * time.Second
)

type Notice struct{ Title, Detail string }

func NoticeSize(scale int) (int32, int32) {
	return int32((NoticeWidth*scale + 50) / 100), int32((NoticeHeight*scale + 50) / 100)
}

func NoticeImage(cards []Notice) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, NoticeWidth, len(cards)*NoticeHeight))
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return img
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 14, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return img
	}
	defer face.Close()
	gold := image.NewUniform(color.RGBA{255, 201, 65, 255})
	for i, c := range cards {
		y := i * NoticeHeight
		for j := 0; j < 54; j++ {
			inset := max(0, 7-min(j, 53-j))
			inset = inset * inset / 9
			draw.Draw(img, image.Rect(inset, y+j, NoticeWidth-inset, y+j+1), image.NewUniform(color.RGBA{21, 22, 27, 242}), image.Point{}, draw.Src)
		}
		draw.Draw(img, image.Rect(11, y+11, 14, y+43), gold, image.Point{}, draw.Src)
		d := font.Drawer{Dst: img, Face: face, Src: image.White, Dot: fixed.P(25, y+22)}
		d.DrawString(c.Title)
		d.Src = gold
		d.Dot = fixed.P(25, y+41)
		d.DrawString(c.Detail)
	}
	return img
}
