//go:build windows

package inventoryscan

import (
	"bssvisuals/internal/roblox"
	"bssvisuals/internal/winapi"
	"image"
	"math"
	"runtime"
)

// DetectBSS читает только верхнюю полосу активного окна. Второе
// значение отличает отсутствие надписей от невозможности проверить кадр.
func DetectBSS(hwnd uintptr) (found, checked bool) {
	if !foreground(hwnd) {
		return false, false
	}
	if minimized, _, _ := winapi.IsIconic.Call(hwnd); minimized != 0 {
		return false, false
	}
	rect, ok := roblox.ClientRect(hwnd)
	if !ok || rect.W < 450 || rect.H < 120 {
		return false, false
	}
	width := min(rect.W, 1240)
	rect.X += rect.W/2 - width/2
	rect.W, rect.H = width, 120
	runtime.LockOSThread()
	im, err := captureRegion(rect)
	runtime.UnlockOSThread()
	if err != nil || !foreground(hwnd) {
		return false, false
	}
	return bssLabels(im), true
}

// Маски букв слева от счётчиков, 48 столбцов, младший бит слева.
// Значения, скорость прироста, заполнение шкал и баффы в маски не входят.
var honeyLabel = [14]uint64{
	0, 0x31c, 0x31c, 0x38cf0fc3c31c, 0x199f8fc7e31c, 0x19999cce63fc, 0x199fdccc73fc,
	0x0f1fdccc731c, 0x0f019cce631c, 0x0e1f9cc7e31c, 0x060f1cc3c31c, 0x060000000000, 0x038000000000, 0x018000000000,
}
var pollenLabel = [14]uint64{
	0x6300000, 0x63000fc, 0x63001fc, 0x07638630e39c, 0x0fe7e633f31c, 0x0ce466333b9c, 0x0cefe63319fc,
	0x0ce7e63318fc, 0x0ce06633381c, 0x0ce7ee73f01c, 0x0ce78e60e01c, 0, 0, 0,
}

func bssLabels(im *image.RGBA) bool {
	center := im.Bounds().Dx() / 2
	// Базовый шаг между плашками 300 px. Ищем оба слова на одной высоте.
	for _, step := range []int{300, 270, 240, 225, 210, 180, 330, 360, 375, 390, 420, 450, 480, 525, 600} {
		scale := float64(step) / 300
		x := center - int(math.Round(293*scale))
		if x < 0 {
			continue
		}
		for y := int(35*scale) - 6; y <= int(35*scale)+6; y++ {
			if matchLabel(im, pollenLabel, x+step, y, scale) && matchLabel(im, honeyLabel, x, y, scale) {
				return true
			}
		}
	}
	return false
}

func matchLabel(im *image.RGBA, mask [14]uint64, left, top int, scale float64) bool {
	for offset := -3; offset <= 3; offset++ {
		if left+offset < 0 || left+offset+int(48*scale) > im.Bounds().Dx() || top < 0 || top+int(14*scale) > im.Bounds().Dy() {
			continue
		}
		ink, hit, extra := 0, 0, 0
		for y, row := range mask {
			yy := top + int((float64(y)+.5)*scale)
			for x := range 48 {
				xx := left + offset + int((float64(x)+.5)*scale)
				c := im.RGBAAt(xx, yy)
				dark := c.R < 130 && c.G < 140 && c.B < 155
				if row&(1<<x) != 0 {
					ink++
					if dark {
						hit++
					}
				} else if dark {
					extra++
				}
			}
			if extra > 78 {
				break
			}
		}
		if extra <= 78 && hit*100 >= ink*68 {
			return true
		}
	}
	return false
}
