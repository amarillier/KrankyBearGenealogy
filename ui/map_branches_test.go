package ui

import (
	"image"
	"image/color"
	"testing"
)

// A small family: Adam has sons Bob and Carl. Bob's daughter Dee marries
// Carl's son Eli (cousins), and their child is Fay. Gina married into the family.
func branchKids(id int64) []int64 {
	return map[int64][]int64{
		1: {2, 3}, // Adam -> Bob, Carl
		2: {4},    // Bob -> Dee
		3: {5},    // Carl -> Eli
		4: {6},    // Dee -> Fay
		5: {6},    // Eli -> Fay
	}[id]
}

func TestBuildBranchSetColours(t *testing.T) {
	bob := branchPerson{ID: 2, Name: "Bob"}
	carl := branchPerson{ID: 3, Name: "Carl"}
	set := buildBranchSet([]branchPerson{bob, carl}, branchKids)

	if set.ColourFor(2) != branchPalette[0] || set.ColourFor(4) != branchPalette[0] {
		t.Errorf("Bob's line should use the first colour")
	}
	if set.ColourFor(5) != branchPalette[1] {
		t.Errorf("Carl's line should use the second colour")
	}
	if set.ColourFor(6) != branchMixed {
		t.Errorf("a child of cousins descends from both branches")
	}
	if set.ColourFor(1) != branchOther || set.ColourFor(99) != branchOther {
		t.Errorf("people outside every branch use the neutral colour")
	}
	if set.Count(0) != 3 || set.Count(1) != 3 { // Bob, Dee, Fay / Carl, Eli, Fay
		t.Errorf("counts = %d, %d", set.Count(0), set.Count(1))
	}
}

func TestBranchSetOffAndLegend(t *testing.T) {
	var off *branchSet
	if off.Active() || off.colourFn() != nil || off.Legend() != nil {
		t.Errorf("a nil set is off")
	}
	one := buildBranchSet([]branchPerson{{ID: 2, Name: "Bob", Birth: "ABT 1702"}}, branchKids)
	l := one.Legend()
	if len(l) != 2 || l[0].Text != "Bob (b. 1702)" || l[1].Text != "Other" {
		t.Errorf("single-branch legend = %+v", l)
	}
	two := buildBranchSet([]branchPerson{{ID: 2, Name: "Bob"}, {ID: 3, Name: "Carl"}}, branchKids)
	if l := two.Legend(); len(l) != 4 || l[2].Text != "Several branches" {
		t.Errorf("two-branch legend = %+v", l)
	}
}

func TestBuildBranchSetCopesWithLoops(t *testing.T) {
	loop := func(id int64) []int64 { return []int64{id%3 + 1} } // 1->2->3->1
	set := buildBranchSet([]branchPerson{{ID: 1}}, loop)
	if set.Count(0) != 3 {
		t.Errorf("a cycle in bad data must not hang or miscount: %d", set.Count(0))
	}
}

func TestBranchAncestors(t *testing.T) {
	// Fay's parents Dee (4) and Eli (5); their parents Bob (2) and Carl (3); both from Adam (1).
	parents := func(id int64) []branchPerson {
		names := map[int64]string{1: "Adam", 2: "Bob", 3: "Carl", 4: "Dee", 5: "Eli"}
		m := map[int64][]int64{6: {4, 5}, 4: {2}, 5: {3}, 2: {1}, 3: {1}}
		var out []branchPerson
		for _, p := range m[id] {
			out = append(out, branchPerson{ID: p, Name: names[p]})
		}
		return out
	}
	all := branchAncestors(6, 10, parents)
	if len(all) != 5 {
		t.Fatalf("Adam must be listed once despite two routes: %+v", all)
	}
	if got := ancestorsAtGeneration(all, 2); len(got) != 2 || got[0].Name != "Bob" {
		t.Errorf("grandparents = %+v", got)
	}
	if got := branchAncestors(6, 1, parents); len(got) != 2 {
		t.Errorf("limit to parents: %+v", got)
	}
	if f := filterAncestors(all, "ca", 10); len(f) != 1 || f[0].Name != "Carl" {
		t.Errorf("filter = %+v", f)
	}
	if generationName(1) != "parent" || generationName(3) != "great-grandparent" || generationName(5) != "3x great-grandparent" {
		t.Errorf("generation names wrong")
	}
}

func TestPathLegsUseBranchColour(t *testing.T) {
	markers := []*MapMarker{
		{PersonID: 7, Type: MarkerBirth, Latitude: 10, Longitude: 10, EventDate: "1900"},
		{PersonID: 7, Type: MarkerDeath, Latitude: 20, Longitude: 20, EventDate: "1950"},
	}
	project := func(lat, lng float64) (float64, float64) { return lat * 10, lng * 10 }
	want := color.RGBA{1, 2, 3, 255}
	legs := buildPathLegsColoured(markers, 0, project, func(int64) (color.RGBA, bool) { return want, true })
	if len(legs) != 1 || legs[0].Col.R != 1 || legs[0].Col.B != 3 {
		t.Errorf("legs = %+v", legs)
	}
	if plain := buildPathLegs(markers, 0, project); plain[0].Col.B != 255 {
		t.Errorf("default colour changed")
	}
}

func TestDrawBranchLegendPaintsSwatches(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	drawBranchLegend(img, []legendEntry{{branchPalette[0], "Bob"}, {branchOther, "Other"}})
	found := false
	for y := 0; y < 300 && !found; y++ {
		for x := 0; x < 400; x++ {
			if img.RGBAAt(x, y) == branchPalette[0] {
				found = true
				break
			}
		}
	}
	if !found {
		t.Errorf("legend swatch not drawn")
	}
	drawBranchLegend(img, nil) // nothing to draw: must not panic
}
