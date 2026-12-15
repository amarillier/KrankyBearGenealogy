package ui

import (
	"image/color"
	"math"
	"sort"
)

// chronologicalPath orders one person's markers into the journey they
// describe: birth first, then marriages, life events and moves in date order,
// ending with death (or the current address for someone living). Events with
// no readable date keep their original relative order and sit after the dated
// ones but before the end of the journey. Consecutive markers at the same
// place are collapsed, since there was no journey between them.
func chronologicalPath(markers []*MapMarker) []*MapMarker {
	type keyed struct {
		m    *MapMarker
		rank int   // 0 birth, 1 everything else, 2 death / current address
		sub  int   // 0 dated, 1 undated (within rank 1)
		when int64 // unix seconds, for dated events
	}
	items := make([]keyed, 0, len(markers))
	for _, m := range markers {
		k := keyed{m: m, rank: 1}
		switch m.Type {
		case MarkerBirth:
			k.rank = 0
		case MarkerDeath, MarkerCurrentAddress:
			k.rank = 2
		}
		if t := parseDateForSort(m.EventDate); !t.IsZero() {
			k.when = t.Unix()
		} else if y := extractYearFromDate(m.EventDate); y > 100 {
			k.when = int64(y-1970) * 365 * 24 * 3600
		} else {
			k.sub = 1
		}
		items = append(items, k)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.sub != b.sub {
			return a.sub < b.sub
		}
		return a.when < b.when
	})

	var path []*MapMarker
	for _, it := range items {
		if n := len(path); n > 0 {
			prev := path[n-1]
			if math.Abs(prev.Latitude-it.m.Latitude) < 1e-4 && math.Abs(prev.Longitude-it.m.Longitude) < 1e-4 {
				continue
			}
		}
		path = append(path, it.m)
	}
	return path
}

// groupByPerson splits markers into one slice per person, in a stable order.
func groupByPerson(markers []*MapMarker) [][]*MapMarker {
	index := map[int64]int{}
	var groups [][]*MapMarker
	for _, m := range markers {
		i, ok := index[m.PersonID]
		if !ok {
			i = len(groups)
			index[m.PersonID] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], m)
	}
	return groups
}

// clipLine clips the segment (x0,y0)-(x1,y1) to the rectangle [0,w]x[0,h]
// (Liang-Barsky). Canvas lines are not clipped by Fyne, so without this a
// long migration path would be drawn across the rest of the window. ok is
// false when no part of the segment is inside.
func clipLine(x0, y0, x1, y1, w, h float64) (cx0, cy0, cx1, cy1 float64, ok bool) {
	dx, dy := x1-x0, y1-y0
	t0, t1 := 0.0, 1.0
	edges := [4][2]float64{{-dx, x0}, {dx, w - x0}, {-dy, y0}, {dy, h - y0}}
	for _, e := range edges {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return 0, 0, 0, 0, false
			}
			continue
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return 0, 0, 0, 0, false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return 0, 0, 0, 0, false
			}
			if r < t1 {
				t1 = r
			}
		}
	}
	return x0 + t0*dx, y0 + t0*dy, x0 + t1*dx, y0 + t1*dy, true
}

// pathLeg is one drawable stretch of a journey, in pixel coordinates. (X1,Y1)
// is the visible end, which falls short of the leg's destination while the
// leg is still growing.
type pathLeg struct {
	X0, Y0, X1, Y1 float64
	Col            color.RGBA
	Arrow          bool // long enough to carry a direction arrowhead
}

// buildPathLegs turns markers into the legs of every person's journey, as of
// the given timeline year (0 shows every journey in full). project converts a
// latitude/longitude to pixels. It is shared by the on-screen map and the GIF
// export so both draw identical journeys.
func buildPathLegs(markers []*MapMarker, year int, project func(lat, lng float64) (float64, float64)) []pathLeg {
	return buildPathLegsColoured(markers, year, project, nil)
}

// buildPathLegsColoured is buildPathLegs with an optional per-person colour (for
// branch colouring). When colourOf is nil, or declines a person, the default
// living/deceased colours are used.
func buildPathLegsColoured(markers []*MapMarker, year int, project func(lat, lng float64) (float64, float64), colourOf func(personID int64) (color.RGBA, bool)) []pathLeg {
	var legs []pathLeg
	for _, person := range groupByPerson(markers) {
		path := chronologicalPath(person)
		if len(path) < 2 {
			continue // need at least 2 places to draw a journey
		}

		// Green for people who are living (they have a current address), blue otherwise.
		col := color.RGBA{R: 100, G: 100, B: 255, A: 200}
		for _, m := range path {
			if m.Type == MarkerCurrentAddress {
				col = color.RGBA{R: 50, G: 200, B: 50, A: 200}
			}
		}
		if colourOf != nil {
			if c, ok := colourOf(path[0].PersonID); ok {
				col = c
				col.A = 220
			}
		}

		for i := 0; i+1 < len(path); i++ {
			a, b := path[i], path[i+1]
			frac := 1.0
			if year > 0 {
				var visible bool
				frac, visible = pathGrowth(extractYearFromDate(a.EventDate), extractYearFromDate(b.EventDate), year)
				if !visible {
					continue
				}
			}
			ax, ay := project(a.Latitude, a.Longitude)
			bx, by := project(b.Latitude, b.Longitude)
			ex, ey := ax+(bx-ax)*frac, ay+(by-ay)*frac
			legs = append(legs, pathLeg{
				X0: ax, Y0: ay, X1: ex, Y1: ey, Col: col,
				Arrow: math.Hypot(ex-ax, ey-ay) > 24,
			})
		}
	}
	return legs
}

// arrowWings returns the two end points of the arrowhead strokes for a leg
// (both strokes start at the leg's visible end).
func arrowWings(l pathLeg) [2][2]float64 {
	ang := math.Atan2(l.Y1-l.Y0, l.X1-l.X0)
	var w [2][2]float64
	for i, side := range [2]float64{-0.45, 0.45} {
		w[i] = [2]float64{l.X1 - 10*math.Cos(ang+side), l.Y1 - 10*math.Sin(ang+side)}
	}
	return w
}
