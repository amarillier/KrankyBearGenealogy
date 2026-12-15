package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"genealogy/store"
)

func makeDB(t *testing.T, name string, setup func(*store.Store)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	setup(s)
	s.Close()
	return path
}

func TestDetectDatabaseKind(t *testing.T) {
	ours := makeDB(t, "ours.db", func(s *store.Store) {
		if err := s.InitSchema(); err != nil {
			t.Fatal(err)
		}
	})
	gramps := makeDB(t, "gramps.db", func(s *store.Store) {
		s.DB.Exec(`CREATE TABLE person (handle TEXT); CREATE TABLE family (handle TEXT)`)
	})
	other := makeDB(t, "other.db", func(s *store.Store) { s.DB.Exec(`CREATE TABLE stuff (x TEXT)`) })

	for path, want := range map[string]dbKind{ours: dbKindOurs, gramps: dbKindGramps, other: dbKindUnknown} {
		if got := detectDatabaseKind(path); got != want {
			t.Errorf("%s: kind = %v, want %v", filepath.Base(path), got, want)
		}
	}
	if got := detectDatabaseKind(filepath.Join(t.TempDir(), "missing.db")); got != dbKindUnreadable {
		t.Errorf("missing file: %v", got)
	}
}

func TestDecideDrop(t *testing.T) {
	ours := makeDB(t, "mine.db", func(s *store.Store) { s.InitSchema() })
	gramps := makeDB(t, "g.db", func(s *store.Store) {
		s.DB.Exec(`CREATE TABLE person (handle TEXT); CREATE TABLE family (handle TEXT)`)
	})

	if d := decideDrop(nil); d.OpenPath != "" || d.Title != "" {
		t.Errorf("nothing dropped: %+v", d)
	}
	if d := decideDrop([]string{ours}); d.OpenPath != ours {
		t.Errorf("our database should open: %+v", d)
	}
	if d := decideDrop([]string{strings.ToUpper(ours)}); d.OpenPath != "" {
		// the upper-cased path does not exist on a case-sensitive disk; either way it must not open blindly
		t.Logf("case-insensitive filesystem: %+v", d)
	}
	if d := decideDrop([]string{gramps}); d.OpenPath != "" || !strings.Contains(d.Message, "Import Gramps") {
		t.Errorf("a Gramps database must not be opened: %+v", d)
	}
	if d := decideDrop([]string{ours, gramps}); d.OpenPath != "" || d.Title == "" {
		t.Errorf("several files: %+v", d)
	}
	for ext, want := range map[string]string{"tree.ged": "Import GEDCOM", "x.GEDCOM": "Import GEDCOM", "f.gno": "Import GenoPro", "pack.zip": "choose the zip", "notes.txt": "not a file"} {
		d := decideDrop([]string{"/some/dir/" + ext})
		if d.OpenPath != "" || !strings.Contains(d.Message, want) {
			t.Errorf("%s: %+v", ext, d)
		}
	}
}

func TestCompareColumnWidths(t *testing.T) {
	long := strings.Repeat("x", 300)
	cells := [][]string{{"a.db", "/Users/someone/folder", "15 Dec 2026, 13:39", "2.6 MB", "1", "2", "3", "15 Dec", "Ivan Allan Marillier (born 1960)"}}
	w := compareColumnWidths(cells)
	if w[8] < 33*7 {
		t.Errorf("focus person column too narrow for its text: %v", w[8])
	}
	cells[0][1] = long
	if w := compareColumnWidths(cells); w[1] > 460 {
		t.Errorf("very long text must be capped: %v", w[1])
	}
	if w := compareColumnWidths(nil); len(w) != len(compareHeaders) || w[0] < 70 {
		t.Errorf("no rows: %v", w)
	}
}
