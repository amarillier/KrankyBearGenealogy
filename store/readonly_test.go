package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InitSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.MigrateSchema(); err != nil {
		t.Fatal(err)
	}
	p := mustPerson(t, s, "Read", "Only")
	if err := s.CreateEvent(&Event{PersonID: p.ID, Type: "Residence", Place: "Here"}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	before, _ := os.ReadFile(path)

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := ro.GetDatabaseStats()
	if err != nil || stats.TotalPeople != 1 || stats.TotalEvents != 1 {
		t.Fatalf("stats through a read-only open: %+v, %v", stats, err)
	}
	if got, err := ro.GetPersonByID(p.ID); err != nil || got.GivenName != "Read" {
		t.Errorf("person lookup: %v", err)
	}
	// Writing must be refused
	if _, err := ro.DB.Exec(`INSERT INTO persons(given_name) VALUES ('Nope')`); err == nil {
		t.Errorf("a read-only database accepted a write")
	}
	ro.Close()

	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Errorf("looking at a database changed the file")
	}

	if _, err := OpenReadOnly(filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Errorf("a missing file should be an error, not an empty database")
	}
}

func TestOpenReadOnlyProtectedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locked.db")
	s, err := OpenWithPassword(path, "correct horse battery")
	if err != nil {
		t.Skip("password-protected databases are not available in this build:", err)
	}
	s.Close()
	if _, err := OpenReadOnly(path); !errors.Is(err, ErrPasswordRequired) {
		t.Errorf("a protected database should ask for its password, got %v", err)
	}
}
