package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"sort"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Branch colouring: the map can colour each person's pins and journey by which
// chosen ancestor they descend from. Surname would not do this job in a family
// where most people share one name, and it cannot tell cousins apart. Someone
// who descends from more than one chosen ancestor (cousins who married) is
// drawn in a separate "several branches" colour so those links stand out.

const maxBranches = 8

// branchPalette is a colour-blind-safe set (Okabe-Ito plus a brown).
var branchPalette = [maxBranches]color.RGBA{
	{230, 159, 0, 255},   // orange
	{86, 180, 233, 255},  // sky blue
	{0, 158, 115, 255},   // green
	{213, 94, 0, 255},    // vermillion
	{204, 121, 167, 255}, // pink
	{0, 114, 178, 255},   // blue
	{240, 228, 66, 255},  // yellow
	{140, 86, 75, 255},   // brown
}

var (
	branchMixed = color.RGBA{30, 30, 30, 255}    // descends from several chosen ancestors
	branchOther = color.RGBA{150, 150, 150, 255} // descends from none (e.g. married in)
)

// branchPerson identifies a person offered as a branch root.
type branchPerson struct {
	ID    int64
	Name  string
	Birth string // birth date text, may be empty
}

// label is the person as shown in the legend: "Name (b. 1702)".
func (p branchPerson) label() string {
	if y := extractYearFromDate(p.Birth); y > 0 {
		return fmt.Sprintf("%s (b. %d)", p.Name, y)
	}
	return p.Name
}

// branchSet records, for every person, which chosen ancestors they descend from.
type branchSet struct {
	Roots []branchPerson
	mask  map[int64]uint16
}

// Active reports whether any branches are chosen. It is safe on a nil set.
func (b *branchSet) Active() bool { return b != nil && len(b.Roots) > 0 }

// ColourFor returns the colour of a person's branch.
func (b *branchSet) ColourFor(personID int64) color.RGBA {
	if !b.Active() {
		return branchOther
	}
	m := b.mask[personID]
	switch {
	case m == 0:
		return branchOther
	case m&(m-1) != 0:
		return branchMixed
	}
	for i := range b.Roots {
		if m == 1<<uint(i) {
			return branchPalette[i]
		}
	}
	return branchOther
}

// Count returns how many people descend from the root at index i.
func (b *branchSet) Count(i int) int {
	n := 0
	for _, m := range b.mask {
		if m&(1<<uint(i)) != 0 {
			n++
		}
	}
	return n
}

// legendEntry is one line of the colour key.
type legendEntry struct {
	Col  color.RGBA
	Text string
}

// Legend lists the colour key: one line per branch, then the two catch-alls.
func (b *branchSet) Legend() []legendEntry {
	if !b.Active() {
		return nil
	}
	var out []legendEntry
	for i, r := range b.Roots {
		out = append(out, legendEntry{branchPalette[i], r.label()})
	}
	if len(b.Roots) > 1 {
		out = append(out, legendEntry{branchMixed, "Several branches"})
	}
	return append(out, legendEntry{branchOther, "Other"})
}

// legendColourFn adapts the set for drawing code: it is nil when branch colouring is off.
func (b *branchSet) colourFn() func(personID int64) (color.RGBA, bool) {
	if !b.Active() {
		return nil
	}
	return func(id int64) (color.RGBA, bool) { return b.ColourFor(id), true }
}

// buildBranchSet marks everyone who descends from each root (the root included).
// children returns a person's children.
func buildBranchSet(roots []branchPerson, children func(id int64) []int64) *branchSet {
	if len(roots) > maxBranches {
		roots = roots[:maxBranches]
	}
	set := &branchSet{Roots: append([]branchPerson(nil), roots...), mask: map[int64]uint16{}}
	for i, r := range roots {
		bit := uint16(1) << uint(i)
		seen := map[int64]bool{r.ID: true}
		queue := []int64{r.ID}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			set.mask[id] |= bit
			for _, c := range children(id) {
				if !seen[c] {
					seen[c] = true
					queue = append(queue, c)
				}
			}
		}
	}
	return set
}

// ancestorChoice is an ancestor offered in the picker.
type ancestorChoice struct {
	branchPerson
	Gen int // 1 = parent, 2 = grandparent, ...
}

// generationName describes how far back an ancestor is.
func generationName(gen int) string {
	switch gen {
	case 1:
		return "parent"
	case 2:
		return "grandparent"
	case 3:
		return "great-grandparent"
	}
	return fmt.Sprintf("%dx great-grandparent", gen-2)
}

// branchAncestors lists the ancestors of a person up to maxGen generations back,
// nearest first. Someone reachable by several routes is listed once, at the
// nearest generation.
func branchAncestors(start int64, maxGen int, parents func(id int64) []branchPerson) []ancestorChoice {
	seen := map[int64]bool{start: true}
	var out []ancestorChoice
	level := []int64{start}
	for gen := 1; gen <= maxGen && len(level) > 0; gen++ {
		var next []int64
		for _, id := range level {
			for _, p := range parents(id) {
				if seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				out = append(out, ancestorChoice{p, gen})
				next = append(next, p.ID)
			}
		}
		level = next
	}
	return out
}

// ancestorsAtGeneration picks the ancestors exactly gen generations back.
func ancestorsAtGeneration(all []ancestorChoice, gen int) []branchPerson {
	var out []branchPerson
	for _, a := range all {
		if a.Gen == gen {
			out = append(out, a.branchPerson)
		}
	}
	if len(out) > maxBranches {
		out = out[:maxBranches]
	}
	return out
}

// filterAncestors returns the choices whose name contains text, nearest first.
func filterAncestors(all []ancestorChoice, text string, limit int) []ancestorChoice {
	text = strings.ToLower(strings.TrimSpace(text))
	var out []ancestorChoice
	for _, a := range all {
		if text == "" || strings.Contains(strings.ToLower(a.Name), text) {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Gen < out[j].Gen })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// drawBranchLegend stamps the colour key at the bottom-left of an image.
func drawBranchLegend(dst *image.RGBA, entries []legendEntry) {
	if len(entries) == 0 {
		return
	}
	const scale, pad = 2, 8
	face := basicfont.Face7x13
	lineH := 13*scale + 6
	textW := 0
	for _, e := range entries {
		if w := font.MeasureString(face, e.Text).Ceil() * scale; w > textW {
			textW = w
		}
	}
	boxW := pad*2 + 14*scale + 6 + textW
	boxH := pad*2 + lineH*len(entries)
	b := dst.Bounds()
	x0, y0 := b.Min.X+12, b.Max.Y-12-boxH
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	white := color.RGBA{255, 255, 255, 255}
	fill := func(r image.Rectangle, c color.RGBA) {
		draw.Draw(dst, r.Intersect(b), &image.Uniform{c}, image.Point{}, draw.Over)
	}
	fill(image.Rect(x0, y0, x0+boxW, y0+boxH), color.RGBA{255, 255, 255, 225})
	for i, e := range entries {
		ty := y0 + pad + i*lineH
		fill(image.Rect(x0+pad, ty+2, x0+pad+14*scale, ty+2+14*scale), color.RGBA{0, 0, 0, 255})
		fill(image.Rect(x0+pad+1, ty+3, x0+pad+14*scale-1, ty+1+14*scale), e.Col)

		small := image.NewRGBA(image.Rect(0, 0, textW/scale+2, 15))
		draw.Draw(small, small.Bounds(), &image.Uniform{white}, image.Point{}, draw.Src)
		(&font.Drawer{Dst: small, Src: image.NewUniform(color.RGBA{0, 0, 0, 255}), Face: face, Dot: fixed.P(0, 11)}).DrawString(e.Text)
		for y := 0; y < small.Bounds().Dy()*scale; y++ {
			for x := 0; x < small.Bounds().Dx()*scale; x++ {
				dx, dy := x0+pad+14*scale+6+x, ty+y
				if image.Pt(dx, dy).In(b) {
					if sp := small.RGBAAt(x/scale, y/scale); sp.R < 200 {
						dst.SetRGBA(dx, dy, sp)
					}
				}
			}
		}
	}
}
