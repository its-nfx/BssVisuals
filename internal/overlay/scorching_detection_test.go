package overlay

import (
	"image/png"
	"math/bits"
	"os"
	"testing"
	"time"
)

func starFrame(t *testing.T, name string) ([]uint32, int) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	var p []uint32
	for y := 0; y < a.Bounds().Dy(); y++ {
		for x := 0; x < a.Bounds().Dx(); x++ {
			r, g, b, _ := a.At(x, y).RGBA()
			p = append(p, r>>8<<16|g>>8<<8|b>>8)
		}
	}
	return p, a.Bounds().Dx()
}

func TestScorchingStar(t *testing.T) {
	for k, want := range map[string]starReading{"0": {left: 30}, "13": {left: 17}, "57s": {seconds: 57}, "51s": {seconds: 51}, "active": {}} {
		p, w := starFrame(t, "testdata/star_"+k+".png")
		if got := readStar(p, w, w); got != want {
			t.Errorf("%s: got %+v want %+v", k, got, want)
		}
		if activeStar(p, w) != (k == "active") {
			t.Errorf("active: %s", k)
		}
	}
}

func TestStarCooldownBoundary(t *testing.T) {
	for sec := 1; sec <= 60; sec++ {
		got := starReading{seconds: sec}.visible()
		if (sec > 15 && got.seconds != 0) || (sec <= 15 && got.seconds != sec) {
			t.Fatalf("%ds: %+v", sec, got)
		}
	}
}

func TestStarNeighbors(t *testing.T) {
	p, w := starFrame(t, "testdata/star_0.png")
	for y := range len(p) / w {
		clear(p[y*w+200 : y*w+240])
	}
	if got := readStar(p, w, w); got != (starReading{}) {
		t.Fatalf("neighbor mistaken for star: %+v", got)
	}
}

func TestStarCounterTransitions(t *testing.T) {
	type sample struct {
		name   string
		x, y   int
		digits []int
		want   starReading
	}
	cases := []sample{
		{"51s", 42, 27, []int{1, 5, 10}, starReading{seconds: 15}},
		{"51s", 42, 27, []int{7, 10}, starReading{seconds: 7}},
		{"13", 67, 27, []int{2, 9}, starReading{left: 1}},
	}
	for n := 1; n <= 9; n++ {
		cases = append(cases, sample{"13", 67, 27, []int{n}, starReading{left: 30 - n}})
	}
	for _, tc := range cases {
		p, w := starFrame(t, "testdata/star_"+tc.name+".png")
		for y := 0; y < 12; y++ {
			i := (tc.y+3+y)*w + tc.x
			clear(p[i-12 : i+17])
			end := i + 15
			for n := len(tc.digits) - 1; n >= 0; n-- {
				d := tc.digits[n]
				width := 0
				for _, line := range starGlyphs[d] {
					width = max(width, bits.Len8(line))
				}
				for x := 0; x < width; x++ {
					if starGlyphs[d][y]>>x&1 != 0 {
						c := uint32(0xffffff)
						if tc.want.seconds > 0 {
							c = 0xce6056
						}
						p[end-width+1+x] = c
					}
				}
				end -= width + 2
			}
		}
		if got := readStar(p, w, w).visible(); got != tc.want {
			t.Errorf("%v: got %+v want %+v", tc.digits, got, tc.want)
		}
	}
}

func TestStarTracker(t *testing.T) {
	var tracker starTracker
	start := time.Unix(100, 0)
	for _, tc := range []struct {
		ms     int
		read   starReading
		active bool
		want   starReading
	}{
		{0, starReading{left: 27}, true, starReading{left: 27}},
		{600, starReading{}, false, starReading{left: 27}},
		{1000, starReading{}, false, starReading{}},
		{2000, starReading{seconds: 24}, true, starReading{}},
		{11000, starReading{}, false, starReading{seconds: 15}},
		{14000, starReading{seconds: 12}, false, starReading{seconds: 12}},
		{20000, starReading{}, false, starReading{seconds: 6}},
		{26000, starReading{}, false, starReading{}},
	} {
		if got := tracker.update(tc.read, tc.active, start.Add(time.Duration(tc.ms)*time.Millisecond)); got != tc.want {
			t.Errorf("%d: %+v want %+v", tc.ms, got, tc.want)
		}
	}
}
