package overlay

import (
	"math/bits"
	"time"
)

const (
	starCooldown = 60
	starActive   = 45
	starGoal     = 30
)

type starReading struct{ seconds, left int }

func redness(p uint32) int { return int(p>>16&255) - int(p>>8&255) }

// Верхняя звезда имеет тёмный фон и широкие красные лучи над счётчиком.
func activeStar(p []uint32, w int) bool {
	for y := 16; y < len(p)/w; y++ {
		for x := 16; x < w-16; x++ {
			i := y*w + x
			// Сплошная красная шкала Pollen и пламя не имеют такой сердцевины.
			core := func(c uint32) bool {
				return c>>16&255 >= 225 && c>>16&255 <= 245 && c>>8&255 >= 45 && c>>8&255 <= 64 && c&255 <= 20
			}
			if !core(p[i]) || !core(p[i-5]) || !core(p[i+4]) || !core(p[i-5*w]) {
				continue
			}
			if redness(p[i-10*w]) > 110 && redness(p[i-5*w-11]) > 100 && redness(p[i-4*w+10]) > 95 &&
				redness(p[i-16*w-15]) < 35 && redness(p[i-16*w+15]) < 35 && redness(p[i-16*w]) < 45 && redness(p[i-2*w-14]) > 90 && redness(p[i-2*w+14]) > 38 {
				return true
			}
		}
	}
	return false
}

// Маски цифр и суффикса s на нижних пассивках. Младший бит слева.
var starGlyphs = [...][12]byte{
	{60, 126, 99, 195, 195, 193, 193, 195, 195, 99, 126, 60},
	{6, 7, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6},
	{56, 126, 198, 192, 192, 96, 56, 12, 6, 2, 254, 255},
	{28, 63, 35, 96, 56, 56, 96, 96, 96, 99, 63, 28},
	{96, 112, 120, 120, 108, 102, 99, 255, 255, 96, 96, 96},
	{127, 127, 3, 63, 127, 98, 192, 192, 96, 112, 63, 31},
	{0, 24, 12, 6, 6, 31, 127, 67, 67, 99, 126, 28},
	{255, 255, 192, 96, 96, 48, 48, 48, 24, 24, 24, 24},
	{28, 126, 98, 98, 62, 126, 99, 67, 67, 99, 126, 28},
	{28, 126, 99, 67, 67, 126, 124, 96, 48, 48, 24, 8},
	{0, 0, 0, 14, 31, 3, 7, 28, 56, 48, 31, 14},
}

// Читаем справа налево. Белые цифры — собрано, красные с s — секунды.
func starNumber(p []uint32, w, i int, cd bool) (int, int) {
	var lines [12]uint32
	for y := range lines {
		for x, c := range p[i+(y+3)*w-12 : i+(y+3)*w+17] {
			ink := min(c>>16&255, c>>8&255, c&255) > 165
			if cd {
				r, g, b := int(c>>16&255), int(c>>8&255), int(c&255)
				ink = r > 110 && r < 210 && g*2-r > -16 && g*2-r < 16 && b*9-r*4 > -63 && b*9-r*4 < 63
			}
			if ink {
				lines[y] |= 1 << x
			}
		}
	}
	var columns, seen uint32
	for _, line := range lines {
		columns |= seen & line
		seen |= line
	}
	end := 27
	total, err := 0, 0
	for n := 0; n < 3; n++ {
		for end >= 0 {
			hits := 0
			for _, line := range lines {
				hits += int(line >> end & 1)
			}
			if hits >= 2 {
				break
			}
			end--
		}
		if end < 0 || n == 0 && end < 25 {
			return -1, 0
		}
		start := end
		for start > 0 && columns>>(start-1)&1 != 0 {
			start--
		}
		if end-start > 8 {
			return -1, 0
		}
		digit, best := -1, 100
		for d, g := range starGlyphs {
			if (d == 10) != (cd && n == 0) || (d == 1) != (end-start < 4) {
				continue
			}
			for dx := -1; dx <= 1; dx++ {
				diff := 0
				for y, line := range lines {
					actual := (line >> start) & ((1 << (end - start + 1)) - 1)
					diff += bits.OnesCount32(actual<<1 ^ uint32(g[y])<<(1+dx))
				}
				if diff < best {
					digit, best = d, diff
				}
			}
		}
		if best > 20 {
			return -1, 0
		}
		err += best
		end = start - 1
		if digit == 10 {
			continue
		}
		if n == 0 || cd && n == 1 {
			total = digit
		} else {
			return total + 10*digit, err
		}
		// Вторая цифра должна примыкать к первой.
		if start < 4 || columns>>(start-4)&15 == 0 {
			break
		}
	}
	return total, err
}

type starTracker struct {
	expiry     time.Time
	lastTokens time.Time
	left       int
}

// При пропусках кадров КД продолжает идти, а токены кратко сохраняются.
func (s *starTracker) update(v starReading, active bool, now time.Time) starReading {
	if v.left > 0 {
		*s = starTracker{left: v.left, lastTokens: now}
		return v
	}
	if v.seconds > 0 {
		s.left = 0
		next := now.Add(time.Duration(v.seconds) * time.Second)
		if s.expiry.Before(now) || next.Before(s.expiry) || next.Sub(s.expiry) > time.Second {
			s.expiry = next
		}
	}
	if active {
		s.left = 0
		return starReading{}
	}
	if s.expiry.After(now) {
		return starReading{seconds: int((s.expiry.Sub(now) + time.Second - 1) / time.Second)}.visible()
	}
	if s.left > 0 && now.Sub(s.lastTokens) < time.Second {
		return starReading{left: s.left}
	}
	return starReading{}
}

func (s starReading) visible() starReading {
	if s.seconds > starCooldown-starActive {
		return starReading{}
	}
	return s
}

func readStar(p []uint32, w, width int) starReading {
	var result starReading
	best := 100
	for y := 13; y < len(p)/w-14; y++ {
		for x := 13; x < width-16; x++ {
			i := y*w + x
			r := redness(p[i])
			// На КД сквозь звезду виден фон. Ищем контраст лучей относительно соседних пикселей.
			ready := r > 170 && p[i]&255 < 20 && redness(p[i-9*w]) >= 13 &&
				redness(p[i-3*w-7]) >= 12 && redness(p[i-3*w+3]) >= 10 &&
				redness(p[i-9*w-8]) <= 0 && redness(p[i-9*w+9]) <= 0 &&
				redness(p[i-10]) <= 5 && redness(p[i+10]) <= 5
			cd := !ready && redness(p[i-4*w-11])-redness(p[i-5*w-11]) >= 14 &&
				redness(p[i-4*w+9])-redness(p[i-5*w+9]) >= 15 &&
				redness(p[i-9*w-2])-redness(p[i-9*w-7]) >= 25
			if !cd && !ready {
				continue
			}

			v, score := starNumber(p, w, i, cd)
			if v < 0 || score >= best {
				continue
			}
			if cd && v > 0 && v <= starCooldown {
				result = starReading{seconds: v}
			} else if ready && v < starGoal {
				result = starReading{left: starGoal - v}
			} else {
				continue
			}
			best = score
		}
	}
	return result
}
