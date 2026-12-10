package ui

import "testing"

func mk(t MarkerType, date string, lat, lon float64) *MapMarker {
	return &MapMarker{Type: t, EventDate: date, Latitude: lat, Longitude: lon, PersonID: 1}
}

func TestChronologicalPath(t *testing.T) {
	birth := mk(MarkerBirth, "1 Jan 1960", -17.8, 31.0)
	move1 := mk(MarkerEvent, "1980", -26.2, 28.0)
	move2 := mk(MarkerEvent, "5 Mar 1990", 34.0, -84.3)
	marry := mk(MarkerMarriage, "2 Feb 1985", -26.2, 28.0) // same place as move1
	undated := mk(MarkerEvent, "", 41.6, -83.5)
	home := mk(MarkerCurrentAddress, "", 36.5, -86.5)

	// Deliberately scrambled input.
	got := chronologicalPath([]*MapMarker{home, move2, undated, birth, marry, move1})
	want := []*MapMarker{birth, move1, move2, undated, home}
	if len(got) != len(want) {
		t.Fatalf("got %d stops, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("stop %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestChronologicalPathDeathLast(t *testing.T) {
	death := mk(MarkerDeath, "1 Jan 1950", 1, 1)
	birth := mk(MarkerBirth, "1 Jan 1900", 2, 2)
	ev := mk(MarkerEvent, "1960", 3, 3) // oddly dated after death: death is still the end
	got := chronologicalPath([]*MapMarker{death, ev, birth})
	if got[0] != birth || got[len(got)-1] != death {
		t.Errorf("birth must be first and death last, got %+v", got)
	}
}

func TestClipLine(t *testing.T) {
	// Fully inside: unchanged.
	x0, y0, x1, y1, ok := clipLine(10, 10, 90, 40, 100, 50)
	if !ok || x0 != 10 || y0 != 10 || x1 != 90 || y1 != 40 {
		t.Errorf("inside segment altered: %v %v %v %v %v", x0, y0, x1, y1, ok)
	}
	// Leaves through the right edge.
	_, _, x1, y1, ok = clipLine(50, 25, 250, 25, 100, 50)
	if !ok || x1 != 100 || y1 != 25 {
		t.Errorf("right-edge clip wrong: %v %v %v", x1, y1, ok)
	}
	// Crosses the whole box.
	x0, _, x1, _, ok = clipLine(-100, 25, 300, 25, 100, 50)
	if !ok || x0 != 0 || x1 != 100 {
		t.Errorf("crossing clip wrong: %v %v %v", x0, x1, ok)
	}
	// Entirely outside.
	if _, _, _, _, ok = clipLine(-50, -50, -10, 200, 100, 50); ok {
		t.Error("outside segment should be rejected")
	}
}
