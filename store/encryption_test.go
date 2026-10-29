package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testPassword = "pw-1234"

// newEngineStore opens a fresh, fully migrated store on the named engine:
// "plain" (the regular SQLite engine) or "protected" (SQLCipher).
func newEngineStore(t *testing.T, engine string) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	var s *Store
	var err error
	if engine == "protected" {
		s, err = OpenWithPassword(path, testPassword)
	} else {
		s, err = Open(path)
	}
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

// eachEngine runs fn against both engines, so anything the app does must work on both.
func eachEngine(t *testing.T, fn func(t *testing.T, s *Store)) {
	t.Helper()
	for _, engine := range []string{"plain", "protected"} {
		t.Run(engine, func(t *testing.T) { fn(t, newEngineStore(t, engine)) })
	}
}

// populate fills s with a representative family and returns a description of what
// the data looks like when read back, so two stores can be compared line by line.
func populate(t *testing.T, s *Store) []string {
	t.Helper()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	jose := &Person{GivenName: "José", Surname: "Müller", Gender: "M", BirthDate: "1931-12-03", BirthPlace: "Zürich, Switzerland",
		DeathDate: "2001-05-06", Notes: "Emigrated; worked as a photographer. 日本語 notes."}
	anna := &Person{GivenName: "Anna", Surname: "O'Brien", Gender: "F", BirthDate: "1935", IsLiving: false}
	kid := &Person{GivenName: "Kid", Surname: "Müller", Gender: "M", BirthDate: "1960-01-01", IsLiving: true}
	for _, p := range []*Person{jose, anna, kid} {
		must("create person", s.CreatePerson(p))
	}
	must("spouse", s.CreateRelationship(&Relationship{SubjectID: jose.ID, ObjectID: anna.ID, Type: "spouse", MarriageDate: "1955-06-15", MarriagePlace: "Bern"}))
	must("child", s.CreateRelationship(&Relationship{SubjectID: jose.ID, ObjectID: kid.ID, Type: "child"}))
	must("event", s.CreateEvent(&Event{PersonID: jose.ID, Type: "Immigration", Date: "1957", Place: "Durban", Note: "by ship"}))
	src := &Source{Title: "1900 Census", Author: "Bureau", SourceType: "census"}
	must("source", s.CreateSource(src))
	must("citation", s.CreateCitation(&Citation{SourceID: src.ID, PersonID: jose.ID, CitationDetail: "sheet 4", Confidence: "high"}))
	must("alt name", s.CreateAlternateName(&AlternateName{PersonID: jose.ID, NameType: "nickname", GivenName: "Joe"}))
	must("todo", s.CreateTodo(&ResearchTodo{PersonID: anna.ID, Description: "find baptism", Priority: "high", Status: "pending"}))

	blob := make([]byte, 300_000)
	rand.New(rand.NewSource(42)).Read(blob)
	m := &Media{Title: "portrait", MediaType: "image", MimeType: "image/jpeg", FullImage: blob, Thumbnail: blob[:2000], FileSize: int64(len(blob)), DateTaken: "1955-06-15"}
	must("media", s.CreateMedia(m))
	must("link media", s.LinkMediaToPerson(m.ID, jose.ID))
	must("fts rebuild", s.RebuildFullTextIndex())

	var out []string
	add := func(format string, args ...interface{}) { out = append(out, fmt.Sprintf(format, args...)) }

	people, err := s.GetPeople()
	must("people", err)
	for _, p := range people {
		add("person %s %s b=%s d=%s living=%v notes=%q created=%v", p.GivenName, p.Surname, p.BirthDate, p.DeathDate, p.IsLiving, p.Notes, !p.CreatedAt.IsZero())
	}
	rels, err := s.GetRelationshipsForPerson(jose.ID)
	must("rels", err)
	for _, r := range rels {
		add("rel %s %s %s %s", r.Type, r.MarriageDate, r.MarriagePlace, r.EndReason)
	}
	events, _ := s.GetEvents(jose.ID)
	cites, _ := s.GetCitationsForPerson(jose.ID)
	alts, _ := s.GetAlternateNames(jose.ID)
	todos, _ := s.GetTodosForPerson(anna.ID)
	add("events=%d cites=%d alts=%d todos=%d", len(events), len(cites), len(alts), len(todos))
	if len(events) == 1 {
		add("event %s %s %s %s", events[0].Type, events[0].Date, events[0].Place, events[0].Note)
	}

	got, err := s.GetMediaByID(m.ID)
	must("media read", err)
	add("media %s date=%s size=%d blobEqual=%v thumbEqual=%v links=%v", got.Title, got.DateTaken, got.FileSize,
		bytes.Equal(got.FullImage, blob), bytes.Equal(got.Thumbnail, blob[:2000]), got.LinkedPeople)

	for _, q := range []string{"müller", "photograph*", "Zürich", "bern", "日本語", "nothingmatches"} {
		hits, err := s.FullTextSearch(q, 50)
		must("fts "+q, err)
		add("fts %q -> %d", q, len(hits))
	}
	ind, _ := s.GetPersonIndicators()
	add("indicators: jose media=%v anna todo=%v jose cite=%v", ind[jose.ID].HasMedia, ind[anna.ID].HasPendingTodo, ind[jose.ID].HasCitation)
	return out
}

func TestBuiltWithFTS5(t *testing.T) {
	s := newEngineStore(t, "protected")
	if !fts5Available(s.DB) {
		t.Fatal("full-text search is missing from the encrypted engine: build and test with -tags sqlite_fts5")
	}
}

func TestEnginesBehaveIdentically(t *testing.T) {
	results := map[string][]string{}
	for _, engine := range []string{"plain", "protected"} {
		results[engine] = populate(t, newEngineStore(t, engine))
	}
	plain, protected := results["plain"], results["protected"]
	if len(plain) < 10 {
		t.Fatalf("workout produced only %d lines", len(plain))
	}
	if len(plain) != len(protected) {
		t.Fatalf("different number of results: %d vs %d", len(plain), len(protected))
	}
	for i := range plain {
		if plain[i] != protected[i] {
			t.Errorf("engines disagree on line %d:\n  plain:     %s\n  protected: %s", i, plain[i], protected[i])
		}
	}
	for _, line := range plain {
		if strings.HasPrefix(line, `fts "müller"`) && !strings.HasSuffix(line, "-> 3") {
			t.Errorf("unexpected full-text result: %s", line)
		}
	}
}

func TestConcurrentUseOnBothEngines(t *testing.T) {
	eachEngine(t, func(t *testing.T, s *Store) {
		seed := &Person{GivenName: "Seed", Surname: "Person"}
		if err := s.CreatePerson(seed); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var reads, writes, errs int64
		var first atomic.Value
		stop := time.Now().Add(1500 * time.Millisecond)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for time.Now().Before(stop) {
					if _, err := s.GetPeople(); err != nil {
						atomic.AddInt64(&errs, 1)
						first.Store(err.Error())
					} else {
						atomic.AddInt64(&reads, 1)
					}
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; time.Now().Before(stop); i++ {
				if err := s.CreatePerson(&Person{GivenName: fmt.Sprintf("G%d", i), Surname: "Writer"}); err != nil {
					atomic.AddInt64(&errs, 1)
					first.Store(err.Error())
				} else {
					atomic.AddInt64(&writes, 1)
				}
			}
		}()
		wg.Wait()
		if errs > 0 {
			t.Errorf("%d errors in %d reads / %d writes; first: %v", errs, reads, writes, first.Load())
		}
		if reads == 0 || writes == 0 {
			t.Errorf("no progress: %d reads, %d writes", reads, writes)
		}
	})
}

func TestIsEncrypted(t *testing.T) {
	dir := t.TempDir()
	if enc, err := IsEncrypted(filepath.Join(dir, "missing.db")); enc || err != nil {
		t.Errorf("missing file: %v, %v", enc, err)
	}
	empty := filepath.Join(dir, "empty.db")
	os.WriteFile(empty, nil, 0o644)
	if enc, _ := IsEncrypted(empty); enc {
		t.Error("empty file should not count as encrypted")
	}
	plain := newEngineStore(t, "plain")
	plain.Checkpoint()
	protected := newEngineStore(t, "protected")
	protected.Checkpoint()
	for name, want := range map[string]bool{"plain": false, "protected": true} {
		s := map[string]*Store{"plain": plain, "protected": protected}[name]
		var path string
		s.DB.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path)
		if enc, err := IsEncrypted(path); enc != want || err != nil {
			t.Errorf("%s: IsEncrypted = %v, %v", name, enc, err)
		}
		if s.Encrypted() != want {
			t.Errorf("%s: Store.Encrypted() = %v", name, s.Encrypted())
		}
	}
	garbage := filepath.Join(dir, "garbage.db")
	os.WriteFile(garbage, bytes.Repeat([]byte{0xAB, 0xCD}, 4096), 0o644)
	if enc, _ := IsEncrypted(garbage); !enc {
		t.Error("a non-SQLite file should be treated as needing a password (and then fail to open)")
	}
}

func TestPasswordOpenFlow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "family.db")
	s, err := OpenWithPassword(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	s.InitSchema()
	s.MigrateSchema()
	s.CreatePerson(&Person{GivenName: "Secret", Surname: "Person"})
	s.Close()

	if _, err := Open(path); !errors.Is(err, ErrPasswordRequired) {
		t.Errorf("Open on protected file: %v, want ErrPasswordRequired", err)
	}
	for _, bad := range []string{"wrong", "PW-1234", testPassword + " ", ""} {
		if _, err := OpenWithPassword(path, bad); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("password %q: %v, want ErrWrongPassword", bad, err)
		}
	}
	s, err = OpenWithPassword(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if people, _ := s.GetPeople(); len(people) != 1 || people[0].GivenName != "Secret" {
		t.Errorf("data not persisted: %+v", people)
	}
	// The file on disk must not reveal the data
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("Secret")) || bytes.HasPrefix(raw, []byte("SQLite format 3")) {
		t.Error("file contents are readable")
	}

	plainPath := filepath.Join(t.TempDir(), "plain.db")
	p, _ := Open(plainPath)
	p.InitSchema()
	p.CreatePerson(&Person{GivenName: "A", Surname: "B"})
	p.Close()
	if _, err := OpenWithPassword(plainPath, "anything"); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("password on plain file: %v, want ErrNotEncrypted", err)
	}
}

func hashFile(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

func TestConvertRoundTrips(t *testing.T) {
	dir := t.TempDir()
	plainPath := filepath.Join(dir, "family.db")
	s, err := Open(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	s.InitSchema()
	s.MigrateSchema()
	original := populate(t, s)
	s.Checkpoint()
	s.Close()
	before := hashFile(t, plainPath)

	same := func(label, path, password string) {
		t.Helper()
		var st *Store
		var err error
		if password == "" {
			st, err = Open(path)
		} else {
			st, err = OpenWithPassword(path, password)
		}
		if err != nil {
			t.Fatalf("%s: open: %v", label, err)
		}
		defer st.Close()
		// Re-read the same facts the workout recorded
		people, _ := st.GetPeople()
		if len(people) != 3 {
			t.Errorf("%s: %d people", label, len(people))
		}
		hits, err := st.FullTextSearch("müller", 50) // two Müllers plus Anna, found through her spouse
		if err != nil || len(hits) != 3 {
			t.Errorf("%s: full-text search gave %d hits, err %v", label, len(hits), err)
		}
		media, _ := st.GetAllMedia()
		if len(media) != 1 {
			t.Fatalf("%s: %d media", label, len(media))
		}
		full, _ := st.GetMediaByID(media[0].ID)
		if len(full.FullImage) != 300_000 || full.DateTaken != "1955-06-15" {
			t.Errorf("%s: media blob %d bytes, date %q", label, len(full.FullImage), full.DateTaken)
		}
	}
	_ = original

	// plain -> protected
	protectedPath := filepath.Join(dir, "family-protected.db")
	if err := ConvertDatabase(plainPath, "", protectedPath, "first pass"); err != nil {
		t.Fatal(err)
	}
	if hashFile(t, plainPath) != before {
		t.Fatal("converting modified the original")
	}
	if enc, _ := IsEncrypted(protectedPath); !enc {
		t.Fatal("result is not encrypted")
	}
	same("protected", protectedPath, "first pass")

	// protected -> protected with a new password
	changedPath := filepath.Join(dir, "family-changed.db")
	if err := ConvertDatabase(protectedPath, "first pass", changedPath, "second pass"); err != nil {
		t.Fatal(err)
	}
	same("changed password", changedPath, "second pass")
	if _, err := OpenWithPassword(changedPath, "first pass"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("old password still works: %v", err)
	}

	// protected -> plain
	backToPlain := filepath.Join(dir, "family-unprotected.db")
	if err := ConvertDatabase(changedPath, "second pass", backToPlain, ""); err != nil {
		t.Fatal(err)
	}
	if enc, _ := IsEncrypted(backToPlain); enc {
		t.Error("password was not removed")
	}
	same("unprotected", backToPlain, "")
}

func TestConvertFailuresLeaveNothingBehind(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.db")
	s, _ := OpenWithPassword(src, "right")
	s.InitSchema()
	s.CreatePerson(&Person{GivenName: "A", Surname: "B"})
	s.Close()
	before := hashFile(t, src)

	dst := filepath.Join(dir, "dst.db")
	if err := ConvertDatabase(src, "wrong", dst, "new"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong source password: %v", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Error("a failed conversion left a file behind")
	}
	if hashFile(t, src) != before {
		t.Error("source was modified")
	}

	os.WriteFile(dst, []byte("already here"), 0o644)
	if err := ConvertDatabase(src, "right", dst, "new"); err == nil {
		t.Error("must refuse to overwrite an existing destination")
	}
	if data, _ := os.ReadFile(dst); string(data) != "already here" {
		t.Error("existing destination was touched")
	}
	if err := ConvertDatabase(filepath.Join(dir, "missing.db"), "", filepath.Join(dir, "x.db"), "p"); err == nil {
		t.Error("missing source should fail")
	}
}

func TestAwkwardPasswordsAndPaths(t *testing.T) {
	passwords := []string{"4444", "it's", `quote"d`, "a&b=c%20d+e", "päss wörd 日本", "emoji🔒key", " leading", "trailing ", "semi;colon", "back\\slash", strings.Repeat("long", 100)}
	dirs := []string{"plain", "with space", "100%done", "hash#tag", "amp&ersand", "ünï", "quote'd"}
	for i, pw := range passwords {
		i, pw := i, pw
		t.Run(fmt.Sprintf("password %d", i), func(t *testing.T) {
			t.Parallel() // each derives its key slowly, on purpose
			checkAwkwardPassword(t, pw, dirs[i%len(dirs)])
		})
	}
	if _, err := OpenWithPassword(filepath.Join(t.TempDir(), "what?.db"), "pw"); err == nil {
		t.Error("a '?' in the path should be refused, not misread")
	}
}

func checkAwkwardPassword(t *testing.T, pw, dirName string) {
	t.Helper()
	{
		dir := filepath.Join(t.TempDir(), dirName)
		path := filepath.Join(dir, "my family.db")
		s, err := OpenWithPassword(path, pw)
		if err != nil {
			t.Fatalf("password %q in %q: %v", pw, dir, err)
		}
		s.InitSchema()
		s.CreatePerson(&Person{GivenName: "X", Surname: "Y"})
		s.Close()
		s, err = OpenWithPassword(path, pw)
		if err != nil {
			t.Fatalf("reopen with %q: %v", pw, err)
		}
		s.Close()
		if _, err := OpenWithPassword(path, pw+"x"); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("password %q+x accepted: %v", pw, err)
		}
		// and through conversion (the ATTACH ... KEY path quotes differently)
		out := filepath.Join(dir, "converted.db")
		if err := ConvertDatabase(path, pw, out, pw+"-new"); err != nil {
			t.Fatalf("convert with %q in %q: %v", pw, dir, err)
		}
		if s, err := OpenWithPassword(out, pw+"-new"); err != nil {
			t.Errorf("converted file with %q: %v", pw, err)
		} else {
			s.Close()
		}
	}
}

func TestReplaceDatabase(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "family.db")
	fresh := filepath.Join(dir, "family-new.db")
	backup := BackupPathFor(orig, "before-password", time.Date(2026, 10, 29, 15, 30, 0, 0, time.UTC))
	if filepath.Base(backup) != "family-before-password-20261029-153000.db" {
		t.Fatalf("backup name = %q", backup)
	}
	os.WriteFile(orig, []byte("ORIGINAL"), 0o644)
	os.WriteFile(orig+"-wal", []byte("WAL"), 0o644)
	os.WriteFile(fresh, []byte("NEW"), 0o644)

	if err := ReplaceDatabase(orig, fresh, backup); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	if read(orig) != "NEW" || read(backup) != "ORIGINAL" || read(backup+"-wal") != "WAL" {
		t.Errorf("after replace: orig=%q backup=%q backup-wal=%q", read(orig), read(backup), read(backup+"-wal"))
	}
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Error("new file should have been moved into place")
	}
	if _, err := os.Stat(orig + "-wal"); !os.IsNotExist(err) {
		t.Error("stale log file left beside the new database")
	}

	// A second attempt must refuse (backup exists) and change nothing
	os.WriteFile(fresh, []byte("NEWER"), 0o644)
	if err := ReplaceDatabase(orig, fresh, backup); err == nil {
		t.Error("must refuse to overwrite an existing backup")
	}
	if read(orig) != "NEW" || read(backup) != "ORIGINAL" || read(fresh) != "NEWER" {
		t.Error("a refused replace changed files")
	}
	// Missing new database: original untouched
	if err := ReplaceDatabase(orig, filepath.Join(dir, "nope.db"), filepath.Join(dir, "b2.db")); err == nil || read(orig) != "NEW" {
		t.Errorf("missing new file: err=%v orig=%q", err, read(orig))
	}
}

func TestRevertReplacement(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "family.db")
	fresh := filepath.Join(dir, "family-new.db")
	backup := filepath.Join(dir, "family-backup.db")
	discard := filepath.Join(dir, "family-failed.db")
	os.WriteFile(orig, []byte("ORIGINAL"), 0o644)
	os.WriteFile(orig+"-wal", []byte("WAL"), 0o644)
	os.WriteFile(fresh, []byte("NEW"), 0o644)
	if err := ReplaceDatabase(orig, fresh, backup); err != nil {
		t.Fatal(err)
	}
	if err := RevertReplacement(orig, backup, discard); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	if read(orig) != "ORIGINAL" || read(orig+"-wal") != "WAL" || read(discard) != "NEW" {
		t.Errorf("after revert: orig=%q wal=%q discard=%q", read(orig), read(orig+"-wal"), read(discard))
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Error("backup should have been moved back")
	}
	if err := RevertReplacement(orig, filepath.Join(dir, "nope.db"), filepath.Join(dir, "x.db")); err == nil {
		t.Error("reverting without a kept original must fail")
	}
}
