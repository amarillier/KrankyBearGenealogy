package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"genealogy/config"
	"genealogy/store"
)

func newCompareStore(t *testing.T, path string, people, events int) *store.Store {
	t.Helper()
	s, err := store.Open(path)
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
	var first int64
	for i := 0; i < people; i++ {
		p := &store.Person{GivenName: "P", Surname: "Test"}
		if err := s.CreatePerson(p); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = p.ID
		}
	}
	for i := 0; i < events; i++ {
		if err := s.CreateEvent(&store.Event{PersonID: first, Type: "Residence", Place: "Here"}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestInspectAndCompareDatabases(t *testing.T) {
	dir := t.TempDir()
	openPath := filepath.Join(dir, "main.db")
	copyPath := filepath.Join(dir, "copy.db")
	missing := filepath.Join(dir, "gone.db")

	openStore := newCompareStore(t, openPath, 3, 1)
	other := newCompareStore(t, copyPath, 5, 4)
	other.Close() // a recent database that is not open

	cfg := &config.Config{FocusUserID: map[string]int64{}}
	before, _ := os.ReadFile(copyPath)

	rows := []dbCompareRow{
		inspectDatabaseForCompare(missing, nil, cfg),
		inspectDatabaseForCompare(copyPath, nil, cfg),
		inspectDatabaseForCompare(openPath, openStore, cfg),
	}
	after, _ := os.ReadFile(copyPath)
	if string(before) != string(after) {
		t.Fatalf("comparing changed a database file")
	}
	if !rows[0].Missing || rows[1].Stats.TotalPeople != 5 || rows[2].Stats.TotalEvents != 1 {
		t.Fatalf("rows = %+v", rows)
	}

	sortCompareRows(rows)
	if !rows[0].IsOpen || rows[1].Path != copyPath || !rows[2].Missing {
		t.Errorf("order should be open, readable, missing: %v / %v / %v", rows[0].Path, rows[1].Path, rows[2].Path)
	}

	cells := compareCells(rows)
	if !strings.HasPrefix(cells[0][0], "● main.db") {
		t.Errorf("open database not marked: %q", cells[0][0])
	}
	if cells[1][4] != "5 (+2)" || cells[1][5] != "4 (+3)" {
		t.Errorf("differences from the open database: people=%q events=%q", cells[1][4], cells[1][5])
	}
	if cells[0][4] != "3" {
		t.Errorf("the open database shows plain counts, got %q", cells[0][4])
	}
	if cells[2][2] != "file not found" {
		t.Errorf("missing file: %q", cells[2][2])
	}
}

func TestCompareMarksNewest(t *testing.T) {
	older := dbCompareRow{Path: "/a/old.db", Stats: store.DatabaseStats{TotalPeople: 1, LastChange: time.Date(2026, 1, 1, 9, 0, 0, 0, time.Local)}}
	newer := dbCompareRow{Path: "/a/new.db", Stats: store.DatabaseStats{TotalPeople: 1, LastChange: time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local)}}
	cells := compareCells([]dbCompareRow{older, newer})
	if strings.Contains(cells[0][7], "★") || !strings.HasSuffix(cells[1][7], "★") {
		t.Errorf("only the newest should be starred: %q %q", cells[0][7], cells[1][7])
	}
	if got := compareCells([]dbCompareRow{newer}); strings.Contains(got[0][7], "★") {
		t.Errorf("a single database needs no star")
	}
}

func TestCompareDatabasePathsListsEachFileOnce(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.db")
	os.WriteFile(real, []byte("x"), 0o644)
	link := filepath.Join(dir, "link.db")
	linked := os.Symlink(real, link) == nil

	recent := []string{real, filepath.Join(dir, "other.db")}
	if linked {
		recent = append(recent, link)
	}
	got := compareDatabasePaths(real, recent)
	if len(got) != 2 || got[0] != real {
		t.Errorf("paths = %v, want the open one first and each file once", got)
	}
	if got := compareDatabasePaths("", []string{"/x.db"}); len(got) != 1 {
		t.Errorf("no open database: %v", got)
	}
}

func TestFormatCount(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1,000", 1398: "1,398", 1234567: "1,234,567", -2500: "-2,500"}
	for in, want := range cases {
		if got := formatCount(in); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", in, got, want)
		}
	}
}
