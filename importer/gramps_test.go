package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gd(vals ...interface{}) GrampsDate { return GrampsDate{Dateval: vals} }

func TestFormatGrampsDate(t *testing.T) {
	cases := []struct {
		name string
		in   GrampsDate
		want string
	}{
		// Gramps stores [day, month, year, slash]
		{"full date", gd(23.0, 7.0, 1930.0, false), "23 JUL 1930"},
		{"month and year", gd(0.0, 7.0, 1930.0, false), "JUL 1930"},
		{"year only", gd(0.0, 0.0, 1897.0, false), "1897"},
		{"no date", gd(0.0, 0.0, 0.0, false), ""},
		{"before", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1775.0, false}, Modifier: 1}, "BEF 1775"},
		{"after", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1775.0, false}, Modifier: 2}, "AFT 1775"},
		{"about", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1775.0, false}, Modifier: 3}, "ABT 1775"},
		{"range", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1899.0, false, 0.0, 0.0, 1905.0, false}, Modifier: 4}, "BET 1899 AND 1905"},
		{"span", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1914.0, false, 0.0, 0.0, 1918.0, false}, Modifier: 5}, "FROM 1914 TO 1918"},
		{"estimated", GrampsDate{Dateval: []interface{}{0.0, 0.0, 1850.0, false}, Quality: 1}, "EST 1850"},
		{"text only", GrampsDate{Modifier: 6, Text: "the day after the flood"}, "the day after the flood"},
		{"unparsed text", GrampsDate{Dateval: []interface{}{0.0, 0.0, 0.0, false}, Text: "Spring 1950"}, "Spring 1950"},
	}
	for _, c := range cases {
		if got := formatGrampsDate(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestGrampsNoteText(t *testing.T) {
	if got := grampsNoteText("plain"); got != "plain" {
		t.Errorf("plain note = %q", got)
	}
	styled := map[string]interface{}{"_class": "StyledText", "string": "styled text"}
	if got := grampsNoteText(styled); got != "styled text" {
		t.Errorf("styled note = %q", got)
	}
}

// Imports the Gramps example database kept in test/gramps, when it is present.
func TestImportGrampsExampleDatabase(t *testing.T) {
	dbPath := filepath.Join("..", "test", "gramps", "6a7f5763", "sqlite.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Skip("Gramps test database not present")
	}
	// Work on a copy so the original is never touched
	copyPath := filepath.Join(t.TempDir(), "sqlite.db")
	data, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	s := newTestStore(t)
	rep, err := ImportGrampsWithOptions(copyPath, s, GrampsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("report: %+v (missing media: %d)", rep, len(rep.MissingMedia))
	if rep.People != 2217 || rep.Events < 250 || rep.Sources != 8 || rep.Citations < 1500 {
		t.Errorf("import brought too little across: %+v", rep)
	}
	// None of the 13 photos were next to the copy, so all are reported missing
	if rep.Media != 0 || len(rep.MissingMedia) != 11 {
		t.Errorf("media without files should be reported: %+v", rep)
	}

	people, _ := s.GetPeople()
	var dated, withNotes, withGender int
	for _, p := range people {
		if strings.Contains(p.BirthDate, "-") || strings.HasPrefix(p.BirthDate, "000") {
			t.Fatalf("birth date still in the old broken format: %q", p.BirthDate)
		}
		if p.BirthDate != "" {
			dated++
		}
		if p.Notes != "" {
			withNotes++
		}
		if p.Gender == "M" || p.Gender == "F" {
			withGender++
		} else if p.Gender != "" {
			t.Fatalf("gender %q is not M or F", p.Gender)
		}
	}
	t.Logf("%d people: %d with birth dates, %d with notes, %d with gender", len(people), dated, withNotes, withGender)
	if dated < 1000 || withNotes != 3 || withGender < 2000 {
		t.Errorf("birth dates, notes or gender not imported")
	}

	// Marriages carry dates and places now
	rels, _ := s.GetRelationships()
	var marriages, withDate int
	for _, r := range rels {
		if r.Type == "spouse" {
			marriages++
			if r.MarriageDate != "" {
				withDate++
			}
		}
	}
	t.Logf("%d spouse links, %d with marriage dates", marriages, withDate)
	if withDate < 100 {
		t.Errorf("marriage dates not imported: %d of %d", withDate, marriages)
	}
}

// Photos are found in a folder the user points at.
func TestImportGrampsFindsMediaInChosenFolder(t *testing.T) {
	dbPath := filepath.Join("..", "test", "gramps", "6a7f5763", "sqlite.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Skip("Gramps test database not present")
	}
	dir := t.TempDir()
	dbCopy := filepath.Join(dir, "db", "sqlite.db")
	if err := os.MkdirAll(filepath.Dir(dbCopy), 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(dbPath)
	if err := os.WriteFile(dbCopy, data, 0o644); err != nil {
		t.Fatal(err)
	}
	photos := filepath.Join(dir, "somewhere", "photos")
	if err := os.MkdirAll(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	// Provide the six example photos named O0..O5.jpg
	for i := 0; i < 6; i++ {
		name := "O" + string(rune('0'+i)) + ".jpg"
		if err := os.WriteFile(filepath.Join(photos, name), testPNG(t, uint8(i*30)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := newTestStore(t)
	rep, err := ImportGrampsWithOptions(dbCopy, s, GrampsOptions{MediaDir: photos})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Media == 0 {
		t.Fatalf("no photos found in the chosen folder: %+v", rep)
	}
	t.Logf("%d photos imported, %d still missing", rep.Media, len(rep.MissingMedia))
}

func TestCheckGrampsMedia(t *testing.T) {
	dbPath := filepath.Join("..", "test", "gramps", "6a7f5763", "sqlite.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Skip("Gramps test database not present")
	}
	dir := t.TempDir()
	dbCopy := filepath.Join(dir, "db", "sqlite.db")
	if err := os.MkdirAll(filepath.Dir(dbCopy), 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(dbPath)
	if err := os.WriteFile(dbCopy, data, 0o644); err != nil {
		t.Fatal(err)
	}

	total, missing, err := CheckGrampsMedia(dbCopy, GrampsOptions{})
	if err != nil || total != 13 || len(missing) != 13 {
		t.Fatalf("nothing available: total=%d missing=%d err=%v", total, len(missing), err)
	}

	// Files beside the database are found without being asked about
	if err := os.WriteFile(filepath.Join(dir, "db", "O0.jpg"), testPNG(t, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, missing, _ = CheckGrampsMedia(dbCopy, GrampsOptions{}); len(missing) != 12 {
		t.Errorf("file beside the database not found: %d missing", len(missing))
	}

	// A chosen folder is searched too
	photos := filepath.Join(dir, "elsewhere")
	if err := os.MkdirAll(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(photos, "O1.jpg"), testPNG(t, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, missing, _ = CheckGrampsMedia(dbCopy, GrampsOptions{MediaDir: photos}); len(missing) != 11 {
		t.Errorf("file in the chosen folder not found: %d missing", len(missing))
	}
}
