package ui

import (
	"testing"
	"time"
)

func TestRenderHeatmapEmpty(t *testing.T) {
	img := renderHeatmap(nil, 100, 80, 20)
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 80 {
		t.Fatalf("unexpected size %v", img.Bounds())
	}
	for _, v := range img.Pix {
		if v != 0 {
			t.Fatal("empty heat map must be fully transparent")
		}
	}
}

func TestRenderHeatmapDensity(t *testing.T) {
	// A cluster of 6 points at (50,50) and one lone point at (150,50).
	var pts []heatPoint
	for i := 0; i < 6; i++ {
		pts = append(pts, heatPoint{50, 50})
	}
	pts = append(pts, heatPoint{150, 50})
	img := renderHeatmap(pts, 200, 100, 30)

	hot := img.RGBAAt(50, 50)
	lone := img.RGBAAt(150, 50)
	far := img.RGBAAt(100, 50)

	if far.A != 0 {
		t.Errorf("area with no points should stay transparent, got alpha %d", far.A)
	}
	if lone.A == 0 || hot.A == 0 {
		t.Fatalf("points should be visible: lone=%v hot=%v", lone, hot)
	}
	if hot.A <= lone.A {
		t.Errorf("cluster should be more opaque than a lone point: %d vs %d", hot.A, lone.A)
	}
	// Colours are premultiplied by alpha, so compare relative to it.
	if int(hot.R)*255/int(hot.A) < 200 || int(hot.B)*255/int(hot.A) > 20 {
		t.Errorf("busiest spot should be red, got %v", hot)
	}
	if lone.R > lone.B {
		t.Errorf("a lone point should look cool (blue), got %v", lone)
	}
}

func TestRenderHeatmapOffImageAndEdges(t *testing.T) {
	// Points partly or wholly outside the image must not panic.
	pts := []heatPoint{{-500, -500}, {-5, -5}, {105, 85}, {1e6, 1e6}}
	img := renderHeatmap(pts, 100, 80, 20)
	if img.RGBAAt(0, 0).A == 0 {
		t.Error("a point just off the corner should still tint the corner")
	}
}

func TestPathGrowth(t *testing.T) {
	cases := []struct {
		name             string
		start, end, year int
		wantFrac         float64
		wantVisible      bool
	}{
		{"before birth", 1850, 1900, 1840, 0, false},
		{"at birth", 1850, 1900, 1850, 0, true},
		{"halfway", 1850, 1900, 1875, 0.5, true},
		{"at end", 1850, 1900, 1900, 1, true},
		{"after end", 1850, 1900, 1990, 1, true},
		{"undated start", 0, 1900, 1800, 1, true},
		{"undated end", 1850, 0, 1851, 1, true},
		{"end not after start", 1900, 1900, 1900, 1, true},
	}
	for _, c := range cases {
		frac, vis := pathGrowth(c.start, c.end, c.year)
		if vis != c.wantVisible || (vis && frac != c.wantFrac) {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.name, frac, vis, c.wantFrac, c.wantVisible)
		}
	}
}

func TestAnimationInterval(t *testing.T) {
	if d := animationInterval(0); d != 500*time.Millisecond {
		t.Errorf("degenerate span: %v", d)
	}
	if d := animationInterval(150); d != 100*time.Millisecond {
		t.Errorf("150 years: %v", d)
	}
	if d := animationInterval(5000); d != 60*time.Millisecond {
		t.Errorf("huge span should clamp to the minimum: %v", d)
	}
}
