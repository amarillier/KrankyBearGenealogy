package ui

import (
	"image"
	"image/color"
	"math"
)

// heatPoint is a map position in pixels, relative to the heat map image.
type heatPoint struct {
	X, Y float64
}

// heatRadiusFor returns the heat kernel radius (in pixels) for an image of
// the given width, so the overlay looks similar on the on-screen map and in
// the larger exported image.
func heatRadiusFor(width int) int {
	r := width / 22
	if r < 24 {
		r = 24
	}
	return r
}

// renderHeatmap draws a density ("heat map") overlay for the given points on
// a transparent image of w x h pixels. Each point adds a smooth round blob of
// the given radius; overlapping blobs build up toward red. Areas with no
// points stay fully transparent so the map shows through.
//
// Intensity is normalised against the busiest spot, but never against less
// than 3 overlapping points, so a handful of scattered events reads as a cool
// blue/green glow rather than being stretched to solid red.
func renderHeatmap(points []heatPoint, w, h, radius int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if len(points) == 0 || w <= 0 || h <= 0 || radius <= 0 {
		return img
	}

	density := make([]float32, w*h)
	r2 := float64(radius * radius)

	for _, p := range points {
		cx, cy := int(math.Round(p.X)), int(math.Round(p.Y))
		x0, x1 := cx-radius, cx+radius
		y0, y1 := cy-radius, cy+radius
		if x1 < 0 || y1 < 0 || x0 >= w || y0 >= h {
			continue // entirely off-image
		}
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if x1 >= w {
			x1 = w - 1
		}
		if y1 >= h {
			y1 = h - 1
		}
		for y := y0; y <= y1; y++ {
			dy := float64(y - cy)
			row := y * w
			for x := x0; x <= x1; x++ {
				dx := float64(x - cx)
				d2 := dx*dx + dy*dy
				if d2 >= r2 {
					continue
				}
				f := 1 - d2/r2
				density[row+x] += float32(f * f) // smooth falloff
			}
		}
	}

	var peak float32 = 3
	for _, v := range density {
		if v > peak {
			peak = v
		}
	}

	for i, v := range density {
		if v <= 0.01 {
			continue
		}
		t := float64(v / peak)
		if t > 1 {
			t = 1
		}
		img.SetRGBA(i%w, i/w, heatColor(t))
	}
	return img
}

// heatColor maps an intensity in (0, 1] to a premultiplied RGBA colour on a
// transparent -> blue -> cyan -> green -> yellow -> red ramp.
func heatColor(t float64) color.RGBA {
	type stop struct {
		at      float64
		r, g, b float64
	}
	stops := []stop{
		{0.00, 0, 0, 255},
		{0.25, 0, 220, 255},
		{0.50, 0, 220, 0},
		{0.75, 255, 230, 0},
		{1.00, 255, 0, 0},
	}

	var r, g, b float64
	switch {
	case t <= stops[0].at:
		r, g, b = stops[0].r, stops[0].g, stops[0].b
	case t >= stops[len(stops)-1].at:
		last := stops[len(stops)-1]
		r, g, b = last.r, last.g, last.b
	default:
		for i := 1; i < len(stops); i++ {
			if t <= stops[i].at {
				a, bb := stops[i-1], stops[i]
				f := (t - a.at) / (bb.at - a.at)
				r = a.r + (bb.r-a.r)*f
				g = a.g + (bb.g-a.g)*f
				b = a.b + (bb.b-a.b)*f
				break
			}
		}
	}

	// Fade in from fully transparent, up to about 70% opaque at the hottest.
	alpha := math.Min(1, t*2.5) * 0.7
	return color.RGBA{
		R: uint8(r * alpha),
		G: uint8(g * alpha),
		B: uint8(b * alpha),
		A: uint8(255 * alpha),
	}
}

// pathGrowth works out how much of a birth-to-end migration path should be
// visible when the timeline is at the given year. It is what lets the Play
// animation draw each journey gradually, rather than a line popping into view.
//
// startYear and endYear are the years of the path's two events (0 when a date
// is missing or unreadable). It returns the visible fraction of the path from
// its start (0..1) and whether any of it should be drawn at all. Paths with a
// missing date, or with the end not later than the start, are drawn in full as
// soon as they have started.
func pathGrowth(startYear, endYear, year int) (frac float64, visible bool) {
	if startYear <= 100 || endYear <= 100 {
		return 1, true // undated: always shown, as before the timeline existed
	}
	if year < startYear {
		return 0, false
	}
	if endYear <= startYear || year >= endYear {
		return 1, true
	}
	return float64(year-startYear) / float64(endYear-startYear), true
}
