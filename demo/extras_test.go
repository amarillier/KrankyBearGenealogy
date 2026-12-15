package demo

import (
	"path/filepath"
	"testing"

	"genealogy/store"
)

func newDemoStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.InitSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.MigrateSchema(); err != nil {
		t.Fatal(err)
	}
	return s
}

func descendantsOf(s *store.Store, id int64) map[int64]bool {
	seen := map[int64]bool{id: true}
	queue := []int64{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		kids, _ := s.GetRelatedPeople(cur, "child")
		for _, k := range kids {
			if !seen[k.ID] {
				seen[k.ID] = true
				queue = append(queue, k.ID)
			}
		}
	}
	return seen
}

func TestGenerateDemoFocusAndExtras(t *testing.T) {
	s := newDemoStore(t)
	focus, err := GenerateDemoData(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPersonByID(focus)
	if err != nil || p.GivenName != "Stanley IV" || p.Surname != "Yelnats" {
		t.Fatalf("focus person = %+v, %v", p, err)
	}

	var events int
	s.DB.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&events)
	if events != len(extraEvents) {
		t.Errorf("events = %d, want %d", events, len(extraEvents))
	}

	// Every place used by an event, marriage, birth or death must have a saved position.
	places := map[string]bool{}
	rows, _ := s.DB.Query(`SELECT place FROM events UNION SELECT birth_place FROM persons UNION SELECT death_place FROM persons UNION SELECT marriage_place FROM relationships`)
	for rows.Next() {
		var pl string
		rows.Scan(&pl)
		if pl != "" && pl != "Unknown" {
			places[pl] = true
		}
	}
	rows.Close()
	for pl := range places {
		if g, _ := s.GetPlaceGeocode(pl); g == nil || g.GeocodeStatus != "success" {
			t.Errorf("no saved map position for %q", pl)
		}
	}
}

func TestDemoFocusDescendsFromElyaTwice(t *testing.T) {
	s := newDemoStore(t)
	focus, _ := GenerateDemoData(s)
	find := func(w who) int64 {
		p, err := func() (*store.Person, error) {
			var id int64
			if err := s.DB.QueryRow(`SELECT id FROM persons WHERE given_name=? AND surname=? AND birth_date=?`, w.Given, w.Surname, w.Born).Scan(&id); err != nil {
				return nil, err
			}
			return s.GetPersonByID(id)
		}()
		if err != nil {
			t.Fatalf("%v: %v", w, err)
		}
		return p.ID
	}
	viaStanley := descendantsOf(s, find(stanley1))
	viaRuth := descendantsOf(s, find(ruth))
	if !viaStanley[focus] || !viaRuth[focus] {
		t.Errorf("Stanley IV should descend from both Stanley I and Ruth (second-cousin parents)")
	}
	if viaStanley[find(walter)] || viaRuth[find(stanley3)] {
		t.Errorf("the two branches should be separate before they meet")
	}
}

func TestAddDemoExtrasIsRepeatable(t *testing.T) {
	s := newDemoStore(t)
	if _, err := GenerateDemoData(s); err != nil {
		t.Fatal(err)
	}
	again, err := AddDemoExtras(s)
	if err != nil {
		t.Fatal(err)
	}
	if again != (ExtrasReport{}) {
		t.Errorf("second run added %s, want nothing", again)
	}
}

func TestAddDemoExtrasOnAnOlderDemo(t *testing.T) {
	// An older demo has the people but no events, and no Stone family or map places.
	s := newDemoStore(t)
	if _, err := GenerateDemoData(s); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM events`, `DELETE FROM place_geocodes`} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := AddDemoExtras(s)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Events != len(extraEvents) || rep.Places != len(demoPlaces) || rep.People != 0 {
		t.Errorf("report = %s", rep)
	}
}
