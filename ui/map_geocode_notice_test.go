package ui

import (
	"path/filepath"
	"testing"

	"genealogy/store"
)

func TestUnlocatedPlacesForPeople(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.InitSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.MigrateSchema(); err != nil {
		t.Fatal(err)
	}

	p := &store.Person{GivenName: "Al", Surname: "Test", BirthPlace: "Salisbury, Rhodesia", DeathPlace: "Unknown"}
	if err := s.CreatePerson(p); err != nil {
		t.Fatal(err)
	}
	other := &store.Person{GivenName: "Bo", Surname: "Test", BirthPlace: "Salisbury, Rhodesia"}
	if err := s.CreatePerson(other); err != nil {
		t.Fatal(err)
	}
	for _, e := range []store.Event{
		{PersonID: p.ID, Type: "Residence", Date: "1990", Place: "Alpharetta, Georgia"},
		{PersonID: p.ID, Type: "Residence", Date: "2000", Place: "Portland, Tennessee"},
		{PersonID: p.ID, Type: "Residence", Date: "2001", Place: ""},
	} {
		e := e
		if err := s.CreateEvent(&e); err != nil {
			t.Fatal(err)
		}
	}

	// Portland is located; Alpharetta was looked up and failed; Salisbury never looked up.
	if err := s.SavePlaceGeocode(&store.PlaceGeocode{PlaceName: "Portland, Tennessee", Latitude: 36.5, Longitude: -86.5, GeocodeStatus: "success"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlaceGeocode(&store.PlaceGeocode{PlaceName: "Alpharetta, Georgia", GeocodeStatus: "failed"}); err != nil {
		t.Fatal(err)
	}

	got := unlocatedPlacesForPeople(s, []int64{p.ID, other.ID})
	byPlace := map[string]UnlocatedPlace{}
	for _, u := range got {
		byPlace[u.Place] = u
	}
	if len(got) != 2 {
		t.Fatalf("want 2 unlocated places, got %d: %+v", len(got), got)
	}
	if a := byPlace["Alpharetta, Georgia"]; a.Waiting || len(a.People) != 1 {
		t.Errorf("Alpharetta should be 'not found' for one person: %+v", a)
	}
	if sal := byPlace["Salisbury, Rhodesia"]; !sal.Waiting || len(sal.People) != 2 {
		t.Errorf("Salisbury should be 'waiting' for two people: %+v", sal)
	}
}
