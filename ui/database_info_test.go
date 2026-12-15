package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"genealogy/config"
	"genealogy/store"
)

func TestFocusPersonSummary(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "family.db")
	s, err := store.Open(dbPath)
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
	p := &store.Person{GivenName: "Stanley", Surname: "Yelnats", BirthDate: "3 DEC 1931", DeathDate: "2001"}
	if err := s.CreatePerson(p); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{FocusUserID: map[string]int64{}}
	if got := focusPersonSummary(s, cfg, dbPath); got != "not set" {
		t.Errorf("no focus person set: %q", got)
	}

	cfg.SetFocusUserForDatabase(dbPath, p.ID)
	if got := focusPersonSummary(s, cfg, dbPath); got != "Stanley Yelnats (1931-2001)" {
		t.Errorf("summary = %q", got)
	}

	// Found again when SQLite reports the path through a symbolic link
	link := filepath.Join(t.TempDir(), "link.db")
	if err := os.Symlink(dbPath, link); err == nil {
		if got := focusPersonFor(cfg, link); got != p.ID {
			t.Errorf("focus person not found through a symbolic link: %d", got)
		}
	}

	// A saved person who has since been deleted is explained, not an error
	cfg.SetFocusUserForDatabase(dbPath, 9999)
	if got := focusPersonSummary(s, cfg, dbPath); got != "not set (the saved person no longer exists)" {
		t.Errorf("deleted focus person: %q", got)
	}
	if got := focusPersonSummary(s, nil, dbPath); got != "not set" {
		t.Errorf("no config: %q", got)
	}
}

func TestFormatInfoTime(t *testing.T) {
	if got := formatInfoTime(time.Time{}); got != "none recorded" {
		t.Errorf("zero time = %q", got)
	}
	if got := formatInfoTime(time.Date(2026, 12, 15, 9, 5, 0, 0, time.Local)); got != "15 Dec 2026, 09:05" {
		t.Errorf("time = %q", got)
	}
}
