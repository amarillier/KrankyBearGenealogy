package importer

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"genealogy/store"
)

func testPNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{shade, uint8(x * 6), uint8(y * 8), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// richTree builds a small database that uses everything the exporter writes.
func richTree(t *testing.T, dir string) (*store.Store, *store.Person, *store.Person) {
	t.Helper()
	s := newTestStore(t)

	longLine := strings.Repeat("Ünïcode long line ", 40) // well over the 200 byte line limit
	allan := &store.Person{GivenName: "Allan", Surname: "Smith", Gender: "M",
		BirthDate: "3 DEC 1931", BirthPlace: "Salisbury, Rhodesia", UID: "uid-allan",
		Notes: "First paragraph.\n\nSecond paragraph after a blank line.\n" + longLine}
	mary := &store.Person{GivenName: "Mary Ann", Surname: "Jones", Gender: "F",
		BirthDate: "1935", DeathDate: "2001", DeathPlace: "Toledo, Ohio"}
	for _, p := range []*store.Person{allan, mary} {
		if err := s.CreatePerson(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateRelationship(&store.Relationship{SubjectID: allan.ID, ObjectID: mary.ID, Type: "spouse",
		MarriageDate: "1958", MarriagePlace: "Pretoria, South Africa"}); err != nil {
		t.Fatal(err)
	}

	events := []store.Event{
		{PersonID: allan.ID, Type: "Residence", Date: "1960", Place: "Alpharetta, Georgia", Note: "Moved for work"},
		{PersonID: allan.ID, Type: "Occupation", Date: "1960", Note: "Civil engineer\nBridges and dams"},
		{PersonID: allan.ID, Type: "Immigration", Date: "12 MAY 1959", Place: "New York, USA"},
		{PersonID: allan.ID, Type: "Military Service", Date: "1950", DateEnd: "1952", Place: "Cape Town"},
		{PersonID: allan.ID, Type: "Burial", Place: "Yorktown, Virginia"},
		{PersonID: mary.ID, Type: "Residence", Date: "1970", Place: "Portland, Tennessee"},
	}
	for i := range events {
		if err := s.CreateEvent(&events[i]); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.CreateAlternateName(&store.AlternateName{PersonID: mary.ID, NameType: "maiden",
		GivenName: "Mary", Surname: "Jones", Notes: "Name before marriage"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAlternateName(&store.AlternateName{PersonID: allan.ID, NameType: "nickname", GivenName: "Al"}); err != nil {
		t.Fatal(err)
	}

	src := &store.Source{Title: "1940 Census", Author: "US Census Bureau", Publication: "Washington",
		Repository: "National Archives", CallNumber: "T627 roll 12", Notes: "Line one\nLine two", SourceType: "census"}
	if err := s.CreateSource(src); err != nil {
		t.Fatal(err)
	}
	unused := &store.Source{Title: "Family Bible", SourceType: "book"}
	if err := s.CreateSource(unused); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCitation(&store.Citation{SourceID: src.ID, PersonID: allan.ID, CitationDetail: "Page 4, line 12",
		Transcription: "Allan Smith, age 8\nborn Rhodesia", Confidence: "high", Notes: "Clear scan"}); err != nil {
		t.Fatal(err)
	}

	// One photo stored in the database, one linked to a file on disk
	embedded := &store.Media{Title: "Wedding", Description: "The wedding day\nin Pretoria", MediaType: "image",
		MimeType: "image/png", FullImage: testPNG(t, 10), DateTaken: "1958-06-14"}
	embedded.FileSize = int64(len(embedded.FullImage))
	if err := s.CreateMedia(embedded); err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(dir, "elsewhere", "farm.png")
	if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
		t.Fatal(err)
	}
	extData := testPNG(t, 200)
	if err := os.WriteFile(ext, extData, 0o644); err != nil {
		t.Fatal(err)
	}
	linked := &store.Media{Title: "The farm", MediaType: "image", MimeType: "image/png",
		ExternalPath: ext, IsExternal: true, FileSize: int64(len(extData))}
	if err := s.CreateMedia(linked); err != nil {
		t.Fatal(err)
	}
	for _, link := range [][2]int64{{embedded.ID, allan.ID}, {embedded.ID, mary.ID}, {linked.ID, allan.ID}} {
		if err := s.LinkMediaToPerson(link[0], link[1]); err != nil {
			t.Fatal(err)
		}
	}
	return s, allan, mary
}

func personByName(t *testing.T, s *store.Store, given string) store.Person {
	t.Helper()
	all, err := s.GetPeople()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if p.GivenName == given {
			return p
		}
	}
	t.Fatalf("no person %q after import", given)
	return store.Person{}
}

func TestExportImportRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src, allan, _ := richTree(t, dir)
	out := filepath.Join(dir, "out", "tree.ged")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}

	rep, err := Export(out, src, ExportOptions{Media: MediaCopied})
	if err != nil {
		t.Fatal(err)
	}
	if rep.People != 2 || rep.Families != 1 || rep.Events != 6 || rep.Sources != 2 || rep.Citations != 1 || rep.MediaItems != 2 {
		t.Errorf("report = %+v", rep)
	}
	if rep.MediaFilesWritten != 2 || len(rep.MissingMedia) != 0 {
		t.Errorf("media report = %+v", rep)
	}

	// Every line a reader sees must be a valid GEDCOM line within the length limit
	text, _ := os.ReadFile(out)
	for _, line := range strings.Split(string(text), "\n") {
		if len(line) > 255 {
			t.Fatalf("line longer than 255 bytes: %.60s...", line)
		}
	}
	if !strings.Contains(string(text), "1 FILE tree_media/") {
		t.Errorf("copied media should use relative paths:\n%s", text)
	}

	// Import into a fresh database, from the same folder so relative paths resolve.
	dst := newTestStore(t)
	imp, err := ImportWithReport(out, dst)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Events != 6 || imp.Media != 2 || imp.Sources != 2 || imp.Citations != 1 || len(imp.MissingMedia) != 0 {
		t.Errorf("import report = %+v", imp)
	}

	a := personByName(t, dst, "Allan")
	if a.BirthDate != "3 DEC 1931" || a.BirthPlace != "Salisbury, Rhodesia" || a.UID != "uid-allan" {
		t.Errorf("person lost fields: %+v", a)
	}
	if a.Notes != allan.Notes {
		t.Errorf("notes changed:\n got %q\nwant %q", a.Notes, allan.Notes)
	}
	m := personByName(t, dst, "Mary Ann")
	if m.DeathDate != "2001" || m.DeathPlace != "Toledo, Ohio" || m.IsLiving {
		t.Errorf("Mary: %+v", m)
	}

	evs, _ := dst.GetEvents(a.ID)
	got := map[string]store.Event{}
	for _, e := range evs {
		got[e.Type] = e
	}
	if len(evs) != 5 {
		t.Fatalf("want 5 events for Allan, got %d: %+v", len(evs), evs)
	}
	if e := got["Residence"]; e.Date != "1960" || e.Place != "Alpharetta, Georgia" || e.Note != "Moved for work" {
		t.Errorf("residence = %+v", e)
	}
	if e := got["Occupation"]; e.Note != "Civil engineer\nBridges and dams" {
		t.Errorf("occupation = %+v", e)
	}
	if e := got["Military Service"]; e.Date != "1950" || e.DateEnd != "1952" || e.Place != "Cape Town" {
		t.Errorf("military = %+v", e)
	}
	if e := got["Burial"]; e.Place != "Yorktown, Virginia" || e.Date != "" {
		t.Errorf("burial = %+v", e)
	}
	if e := got["Immigration"]; e.Date != "12 MAY 1959" {
		t.Errorf("immigration = %+v", e)
	}

	alts, _ := dst.GetAlternateNames(m.ID)
	if len(alts) != 1 || alts[0].NameType != "maiden" || alts[0].Notes != "Name before marriage" {
		t.Errorf("alternate names = %+v", alts)
	}
	if alts, _ := dst.GetAlternateNames(a.ID); len(alts) != 1 || alts[0].NameType != "nickname" || alts[0].GivenName != "Al" {
		t.Errorf("nickname = %+v", alts)
	}

	cites, _ := dst.GetCitationsForPerson(a.ID)
	if len(cites) != 1 || cites[0].CitationDetail != "Page 4, line 12" || cites[0].Confidence != "high" ||
		cites[0].Transcription != "Allan Smith, age 8\nborn Rhodesia" || cites[0].Notes != "Clear scan" {
		t.Errorf("citations = %+v", cites)
	}
	srcs, _ := dst.GetAllSources()
	byTitle := map[string]store.Source{}
	for _, s := range srcs {
		byTitle[s.Title] = s
	}
	if c := byTitle["1940 Census"]; c.Author != "US Census Bureau" || c.Repository != "National Archives" ||
		c.CallNumber != "T627 roll 12" || c.SourceType != "census" || c.Notes != "Line one\nLine two" {
		t.Errorf("census source = %+v", c)
	}
	if _, ok := byTitle["Family Bible"]; !ok {
		t.Errorf("uncited source dropped from a full export")
	}

	media, _ := dst.GetMediaForPerson(a.ID)
	if len(media) != 2 {
		t.Fatalf("Allan should have 2 media, got %d", len(media))
	}
	var wedding *store.Media
	for i := range media {
		if media[i].Title == "Wedding" {
			wedding = &media[i]
		}
	}
	if wedding == nil || wedding.Description != "The wedding day\nin Pretoria" || wedding.DateTaken != "1958-06-14" ||
		wedding.MimeType != "image/png" || wedding.MediaType != "image" {
		t.Fatalf("wedding = %+v", wedding)
	}
	full, _ := dst.GetMediaByID(wedding.ID)
	if !bytes.Equal(full.FullImage, testPNG(t, 10)) || len(full.Thumbnail) == 0 {
		t.Errorf("wedding photo bytes or thumbnail missing")
	}
	if links, _ := dst.GetLinkedPeopleForMedia(wedding.ID); len(links) != 2 {
		t.Errorf("the shared photo should stay linked to both people, got %v", links)
	}
}

func TestExportMediaModes(t *testing.T) {
	dir := t.TempDir()
	src, _, _ := richTree(t, dir)

	// MediaNone: no OBJE at all, no folder
	none := filepath.Join(dir, "none.ged")
	rep, err := Export(none, src, ExportOptions{Media: MediaNone})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(none); strings.Contains(string(b), "OBJE") || rep.MediaFolder != "" {
		t.Errorf("MediaNone wrote media")
	}

	// MediaLinked: the on-disk file by full path, the database photo extracted
	linked := filepath.Join(dir, "linked.ged")
	rep, err = Export(linked, src, ExportOptions{Media: MediaLinked})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(linked)
	farm := filepath.Join(dir, "elsewhere", "farm.png")
	if !strings.Contains(string(b), "1 FILE "+farm) {
		t.Errorf("linked export should reference %s:\n%s", farm, b)
	}
	if !strings.Contains(string(b), "1 FILE linked_media/Wedding.png") || rep.MediaFilesWritten != 1 {
		t.Errorf("database photo should be written to the media folder: written=%d\n%s", rep.MediaFilesWritten, b)
	}

	// A linked file that has gone missing is reported, not fatal
	if err := os.Remove(farm); err != nil {
		t.Fatal(err)
	}
	rep, err = Export(filepath.Join(dir, "missing.ged"), src, ExportOptions{Media: MediaLinked})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.MissingMedia) != 1 || rep.MissingMedia[0] != farm {
		t.Errorf("missing media = %v", rep.MissingMedia)
	}
}

func TestExportBranchKeepsOnlyBranch(t *testing.T) {
	dir := t.TempDir()
	s, allan, mary := richTree(t, dir)
	child := &store.Person{GivenName: "Chris", Surname: "Smith"}
	other := &store.Person{GivenName: "Stranger", Surname: "Nobody"}
	for _, p := range []*store.Person{child, other} {
		if err := s.CreatePerson(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, parent := range []int64{allan.ID, mary.ID} {
		if err := s.CreateRelationship(&store.Relationship{SubjectID: parent, ObjectID: child.ID, Type: "child"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateEvent(&store.Event{PersonID: other.ID, Type: "Residence", Place: "Nowhere"}); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "branch.ged")
	rep, err := ExportBranch(out, s, allan.ID, ExportOptions{Media: MediaCopied})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if rep.People != 3 || strings.Contains(string(b), "Stranger") || strings.Contains(string(b), "Nowhere") {
		t.Errorf("branch export leaked people or events: %+v\n%s", rep, b)
	}
	if rep.Sources != 1 || strings.Contains(string(b), "Family Bible") {
		t.Errorf("a branch export should only carry sources its people cite: %+v", rep)
	}
}

// Files from another computer: a Windows path from Gramps or PAF, found again by
// its tail under the GEDCOM file's folder.
func TestImportLocatesMovedMediaFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Photos", "Family"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := testPNG(t, 99)
	if err := os.WriteFile(filepath.Join(dir, "Photos", "Family", "gran.png"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.png"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	ged := `0 HEAD
0 @I1@ INDI
1 NAME Gran /Smith/
1 OBJE
2 FILE C:\\Users\\Someone\\Pictures\\Photos\\Family\\gran.png
3 FORM png
2 TITL Granny
1 OBJE @M1@
1 OBJE @M2@
0 @M1@ OBJE
1 FILE ../nowhere/plain.png
2 TITL Plain
0 @M2@ OBJE
1 FILE D:\\gone\\lost.jpg
2 TITL Lost
0 TRLR
`
	path := filepath.Join(dir, "in.ged")
	if err := os.WriteFile(path, []byte(ged), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newTestStore(t)
	rep, err := ImportWithReport(path, s)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Media != 2 || len(rep.MissingMedia) != 1 || !strings.Contains(rep.MissingMedia[0], "lost.jpg") {
		t.Errorf("report = %+v", rep)
	}
	p := personByName(t, s, "Gran")
	media, _ := s.GetMediaForPerson(p.ID)
	titles := map[string]bool{}
	for _, m := range media {
		titles[m.Title] = true
	}
	if len(media) != 2 || !titles["Granny"] || !titles["Plain"] {
		t.Errorf("media = %+v", media)
	}
}

func TestParseLifeEvents(t *testing.T) {
	ged := `0 HEAD
0 @I1@ INDI
1 NAME Test /Person/
1 RESI
2 DATE FROM 1990 TO 2001
2 PLAC Portland, Tennessee
2 NOTE A long note that
3 CONC  continues here
3 CONT and a new line
1 OCCU Farmer
2 DATE 1980
1 EVEN
2 TYPE Pilgrimage
2 DATE 1999
2 SOUR @S1@
3 PAGE p. 3
1 CHR
2 DATE 1 JAN 1930
1 RESI
0 @S1@ SOUR
1 TITL A Book
0 TRLR
`
	parsed, err := ParseGedcomReader(strings.NewReader(ged))
	if err != nil {
		t.Fatal(err)
	}
	pp := parsed.People[0]
	if len(pp.Events) != 5 {
		t.Fatalf("events = %d", len(pp.Events))
	}
	r := pp.Events[0]
	if r.Type != "Residence" || r.Date != "1990" || r.DateEnd != "2001" || r.Place != "Portland, Tennessee" ||
		r.Note != "A long note that continues here\nand a new line" {
		t.Errorf("residence = %+v", r)
	}
	if o := pp.Events[1]; o.Type != "Occupation" || o.Note != "Farmer" || o.Date != "1980" {
		t.Errorf("occupation = %+v", o)
	}
	if e := pp.Events[2]; e.Type != "Pilgrimage" || e.Date != "1999" {
		t.Errorf("custom event = %+v", e)
	}
	if len(pp.Citations) != 1 || pp.Citations[0].Detail != "p. 3" || pp.Citations[0].Context != "Pilgrimage" {
		t.Errorf("citation on an event = %+v", pp.Citations)
	}
	if e := pp.Events[3]; e.Type != "Christening" || e.Date != "1 JAN 1930" {
		t.Errorf("christening = %+v", e)
	}

	// An empty "1 RESI" is read but never stored
	s := newTestStore(t)
	rep, err := writeParsedForTest(t, parsed, s)
	if err != nil || rep.Events != 4 {
		t.Errorf("stored %d events, err %v (want 4: the empty residence is skipped)", rep.Events, err)
	}
}

func writeParsedForTest(t *testing.T, parsed *ParsedGedcom, s *store.Store) (extrasCount, error) {
	t.Helper()
	_, n, err := writeParsed(parsed, s)
	return n, err
}

// Merging the same file twice must not duplicate events or media.
func TestMergeTwiceAddsNothing(t *testing.T) {
	dir := t.TempDir()
	src, _, _ := richTree(t, dir)
	out := filepath.Join(dir, "m.ged")
	if _, err := Export(out, src, ExportOptions{Media: MediaCopied}); err != nil {
		t.Fatal(err)
	}
	dst := newTestStore(t)
	if err := Import(out, dst); err != nil {
		t.Fatal(err)
	}

	parsed, err := ParseGedcom(out)
	if err != nil {
		t.Fatal(err)
	}
	plan := MergePlan{}
	existing, _ := dst.GetPeople()
	for _, pp := range parsed.People {
		for _, e := range existing {
			if e.GivenName == pp.Person.GivenName && e.Surname == pp.Person.Surname {
				plan[pp.GedID] = PersonPlan{Action: ActionMerge, ExistingID: e.ID}
			}
		}
	}
	res, err := ApplyMerge(dst, parsed, plan)
	if err != nil {
		t.Fatal(err)
	}
	if res.EventsAdded != 0 || res.MediaAdded != 0 || res.CitationsAdded != 0 {
		t.Errorf("second merge added things: %s", res)
	}
}

// The zip holds the GEDCOM file and its media folder, and imports after unpacking elsewhere.
func TestExportZipUnpacksAndImports(t *testing.T) {
	dir := t.TempDir()
	src, _, _ := richTree(t, dir)
	out := filepath.Join(dir, "out", "tree.ged")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := Export(out, src, ExportOptions{Media: MediaCopied, Zip: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ZipPath != filepath.Join(dir, "out", "tree.zip") {
		t.Fatalf("zip path = %q", rep.ZipPath)
	}

	zr, err := zip.OpenReader(rep.ZipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	elsewhere := t.TempDir()
	for _, f := range zr.File {
		names[f.Name] = true
		dst := filepath.Join(elsewhere, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"tree.ged", "tree_media/Wedding.png", "tree_media/farm.png"} {
		if !names[want] {
			t.Errorf("zip is missing %s: has %v", want, names)
		}
	}

	// Unpacked in a different place, with the originals gone, it still imports with its photos
	if err := os.RemoveAll(filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	dst := newTestStore(t)
	imp, err := ImportWithReport(filepath.Join(elsewhere, "tree.ged"), dst)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Media != 2 || len(imp.MissingMedia) != 0 {
		t.Errorf("import from the unpacked zip: %+v", imp)
	}
}

// A zip exported by KrankyBear imports directly: people, events and photos, with the
// unpacked copy removed afterwards.
func TestImportDirectFromZip(t *testing.T) {
	dir := t.TempDir()
	src, _, _ := richTree(t, dir)
	out := filepath.Join(dir, "out", "tree.ged")
	os.MkdirAll(filepath.Dir(out), 0o755)
	rep, err := Export(out, src, ExportOptions{Media: MediaCopied, Zip: true})
	if err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "moved.zip") // somewhere else, under another name
	data, _ := os.ReadFile(rep.ZipPath)
	os.WriteFile(zipPath, data, 0o644)
	os.RemoveAll(filepath.Join(dir, "out")) // the originals are gone

	dst := newTestStore(t)
	imp, err := ImportWithReport(zipPath, dst)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Media != 2 || len(imp.MissingMedia) != 0 || imp.People == 0 || imp.Events == 0 {
		t.Errorf("import from zip: %+v", imp)
	}

	// Parsing alone leaves the unpacked folder until Cleanup is called, and Cleanup is repeatable.
	parsed, err := ParseGedcom(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parsed.BaseDir); err != nil {
		t.Fatalf("unpacked folder should exist until cleaned up: %v", err)
	}
	parsed.Cleanup()
	parsed.Cleanup()
	if _, err := os.Stat(parsed.BaseDir); !os.IsNotExist(err) {
		t.Errorf("unpacked folder was not removed")
	}
}

func TestGedcomZipRejectsBadArchives(t *testing.T) {
	build := func(entries map[string]string) string {
		p := filepath.Join(t.TempDir(), "x.zip")
		f, _ := os.Create(p)
		zw := zip.NewWriter(f)
		for name, body := range entries {
			w, _ := zw.Create(name)
			w.Write([]byte(body))
		}
		zw.Close()
		f.Close()
		return p
	}
	ged := "0 HEAD\n0 @I1@ INDI\n1 NAME A /B/\n0 TRLR\n"
	cases := map[string]map[string]string{
		"no GEDCOM":    {"readme.txt": "hi"},
		"two GEDCOMs":  {"a.ged": ged, "b.ged": ged},
		"path escape":  {"../evil.ged": ged},
		"absolute":     {"/etc/evil.ged": ged},
		"drive letter": {"C:/evil.ged": ged},
	}
	for name, entries := range cases {
		if _, err := ParseGedcom(build(entries)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// One GEDCOM at the top beats a nested one, and Mac metadata is ignored.
	p := build(map[string]string{"tree.ged": ged, "old/backup.ged": ged, "__MACOSX/._tree.ged": "junk"})
	parsed, err := ParseGedcom(p)
	if err != nil || len(parsed.People) != 1 {
		t.Fatalf("top-level GEDCOM: %v %+v", err, parsed)
	}
	parsed.Cleanup()
	if _, err := ParseGedcom(filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Errorf("missing zip should fail")
	}
}
