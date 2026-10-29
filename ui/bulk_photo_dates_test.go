package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

func TestNormalizeBulkDate(t *testing.T) {
	cases := []struct {
		in, stored, iso string
		ok              bool
	}{
		{"1955-07-01", "1955-07-01", "1955-07-01", true},
		{" 1955-07-01 ", "1955-07-01", "1955-07-01", true},
		{"3 Dec 1955", "1955-12-03", "1955-12-03", true},
		{"03 Dec 1955", "1955-12-03", "1955-12-03", true},
		{"1955", "1955", "", true},
		{"Jun 1955", "Jun 1955", "", true},
		{"abt 1950", "abt 1950", "", true},
		{"bef 3 Dec 1955", "bef 3 Dec 1955", "", true},
		{"October 1955", "October 1955", "", true}, // "Oct-o-ber" must not look like a range
		{"1955-02-30", "", "", false},
		{"", "", "", false},
		{"sometime", "", "", false},
	}
	for _, c := range cases {
		stored, iso, err := normalizeBulkDate(c.in)
		if (err == nil) != c.ok || stored != c.stored || iso != c.iso {
			t.Errorf("normalizeBulkDate(%q) = %q, %q, %v; want %q, %q, ok=%v", c.in, stored, iso, err, c.stored, c.iso, c.ok)
		}
	}
}

func TestDecideBulkDate(t *testing.T) {
	stored := store.Media{MediaType: "image", MimeType: "image/jpeg"}
	linked := store.Media{MediaType: "image", MimeType: "image/jpeg", IsExternal: true, ExternalPath: "/x/a.jpg"}
	png := store.Media{MediaType: "image", MimeType: "image/png"}
	dated := store.Media{MediaType: "image", MimeType: "image/jpeg", DateTaken: "2001-01-01"}
	withExif := bulkDateOptions{SetDate: "1955-07-01", WriteEXIF: true, SaveCopies: true, OnlyUndated: true}

	check := func(label string, m store.Media, o bulkDateOptions, want bulkDecision) {
		t.Helper()
		if got := decideBulkDate(&m, o); got != want {
			t.Errorf("%s:\n got  %+v\n want %+v", label, got, want)
		}
	}
	check("stored jpeg", stored, withExif, bulkDecision{NewDate: "1955-07-01", ISO: "1955-07-01", WriteEXIF: true})
	check("linked jpeg", linked, withExif, bulkDecision{NewDate: "1955-07-01", ISO: "1955-07-01", SaveCopy: true})
	check("png gets the record date only", png, withExif, bulkDecision{NewDate: "1955-07-01", Note: "not a JPEG photo"})
	check("already dated is skipped", dated, withExif, bulkDecision{Skip: true, SkipReason: "already has a date"})
	overwrite := withExif
	overwrite.OnlyUndated = false
	check("overwrite", dated, overwrite, bulkDecision{NewDate: "1955-07-01", ISO: "1955-07-01", WriteEXIF: true})
	check("partial date: record only", stored, bulkDateOptions{SetDate: "1955", WriteEXIF: true},
		bulkDecision{NewDate: "1955", Note: "the date is not complete (EXIF needs a full date)"})
	check("copies off", linked, bulkDateOptions{SetDate: "1955-07-01", WriteEXIF: true},
		bulkDecision{NewDate: "1955-07-01", Note: "linked file (copies are off)"})
	check("exif off", stored, bulkDateOptions{SetDate: "1955-07-01"}, bulkDecision{NewDate: "1955-07-01"})
	// keep each photo's own date: only EXIF is written
	check("keep own date", dated, bulkDateOptions{WriteEXIF: true}, bulkDecision{ISO: "2001-01-01", WriteEXIF: true})
	check("keep own, undated", stored, bulkDateOptions{WriteEXIF: true}, bulkDecision{Skip: true, SkipReason: "no date to write"})
	same := store.Media{MediaType: "image", MimeType: "image/jpeg", DateTaken: "1955-07-01"}
	check("same date, exif off", same, bulkDateOptions{SetDate: "1955-07-01"}, bulkDecision{Skip: true, SkipReason: "nothing to change"})
}

type bulkFixture struct {
	s                                                     *store.Store
	dir                                                   string
	storedPlain, storedExif, storedDated, storedPartial   int64
	png, linked, linkedDated, linkedMissing               int64
	linkedPath, linkedDatedPath                           string
	linkedBytes, linkedDatedBytes, datedBlob, partialBlob []byte
}

func newBulkFixture(t *testing.T) *bulkFixture {
	t.Helper()
	f := &bulkFixture{s: newExportTestStore(t), dir: t.TempDir()}
	add := func(m *store.Media) int64 {
		t.Helper()
		if m.MediaType == "" {
			m.MediaType = "image"
		}
		if err := f.s.CreateMedia(m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	f.datedBlob = testJPEG(t, "2001:02:03 10:11:12")
	f.partialBlob = testJPEG(t, "")
	f.storedPlain = add(&store.Media{Title: "scan1", MimeType: "image/jpeg", FullImage: testJPEG(t, "")})
	f.storedExif = add(&store.Media{Title: "camera", MimeType: "image/jpeg", FullImage: testJPEG(t, "2019:05:06 07:08:09")})
	f.storedDated = add(&store.Media{Title: "already", MimeType: "image/jpeg", DateTaken: "2001-02-03", FullImage: f.datedBlob})
	f.storedPartial = add(&store.Media{Title: "partial", MimeType: "image/jpeg", DateTaken: "1960", FullImage: f.partialBlob})
	f.png = add(&store.Media{Title: "pic", MimeType: "image/png", FullImage: []byte("\x89PNG\r\n\x1a\nfake")})

	f.linkedPath = filepath.Join(f.dir, "linked.jpg")
	f.linkedBytes = testJPEG(t, "")
	writeFileT(t, f.linkedPath, f.linkedBytes)
	f.linked = add(&store.Media{Title: "linked", MimeType: "image/jpeg", IsExternal: true, ExternalPath: f.linkedPath})
	f.linkedDatedPath = filepath.Join(f.dir, "linked-dated-already.jpg")
	f.linkedDatedBytes = testJPEG(t, "")
	writeFileT(t, f.linkedDatedPath, f.linkedDatedBytes)
	f.linkedDated = add(&store.Media{Title: "linkedDated", MimeType: "image/jpeg", DateTaken: "2010-10-10", IsExternal: true, ExternalPath: f.linkedDatedPath})
	f.linkedMissing = add(&store.Media{Title: "gone", MimeType: "image/jpeg", IsExternal: true, ExternalPath: filepath.Join(f.dir, "missing.jpg")})
	return f
}

func (f *bulkFixture) ids() []int64 {
	return []int64{f.storedPlain, f.storedExif, f.storedDated, f.storedPartial, f.png, f.linked, f.linkedDated, f.linkedMissing}
}

func (f *bulkFixture) media(t *testing.T, id int64) *store.Media {
	t.Helper()
	m, err := f.s.GetMediaByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestApplyBulkDatesFillsUndatedOnly(t *testing.T) {
	f := newBulkFixture(t)
	opts := bulkDateOptions{SetDate: "1955-07-01", OnlyUndated: true, WriteEXIF: true, SaveCopies: true}

	all, _ := f.s.GetAllMedia()
	plan := planBulkDates(all, opts)
	if plan.Selected != 8 || plan.Records != 5 || plan.StoredPhotos != 2 || plan.Copies != 2 || plan.Skipped != 3 {
		t.Errorf("plan = %+v", plan)
	}

	var reports int
	res := applyBulkDates(f.s, f.ids(), opts, func(int, string) { reports++ })
	if res.RecordsUpdated != 5 || res.StoredWritten != 2 || res.CopiesSaved != 1 || res.Skipped != 3 || res.FailureCount != 1 {
		t.Errorf("result = %+v", res)
	}
	if reports == 0 {
		t.Error("no progress reported")
	}

	// undated stored photos: record date and EXIF
	for _, id := range []int64{f.storedPlain, f.storedExif} {
		m := f.media(t, id)
		if got, ok := exifdate.DateTaken(m.FullImage); !ok || got != "1955-07-01" || m.DateTaken != "1955-07-01" {
			t.Errorf("%s: record %q, exif %q %v", m.Title, m.DateTaken, got, ok)
		}
		if m.FileSize != int64(len(m.FullImage)) {
			t.Errorf("%s: size %d vs data %d", m.Title, m.FileSize, len(m.FullImage))
		}
	}
	// the camera photo keeps its time of day
	if m := f.media(t, f.storedExif); !bytes.Contains(m.FullImage, []byte("1955:07:01 07:08:09")) {
		t.Error("time of day should be kept")
	}
	// PNG: record only
	if m := f.media(t, f.png); m.DateTaken != "1955-07-01" || !bytes.HasPrefix(m.FullImage, []byte("\x89PNG")) {
		t.Errorf("png: %q", m.DateTaken)
	}
	// already dated: completely untouched
	if m := f.media(t, f.storedDated); m.DateTaken != "2001-02-03" || !bytes.Equal(m.FullImage, f.datedBlob) {
		t.Error("an already dated photo was changed")
	}
	// partial "1960" counts as dated, so it is left alone
	if m := f.media(t, f.storedPartial); m.DateTaken != "1960" || !bytes.Equal(m.FullImage, f.partialBlob) {
		t.Error("a photo with a partial date was changed")
	}
	// linked: record updated, original untouched, one dated copy made beside it
	m := f.media(t, f.linked)
	if m.DateTaken != "1955-07-01" || m.ExternalPath != f.linkedPath {
		t.Errorf("linked record: %q -> %q", m.DateTaken, m.ExternalPath)
	}
	if after, _ := os.ReadFile(f.linkedPath); !bytes.Equal(after, f.linkedBytes) {
		t.Error("the linked ORIGINAL was modified")
	}
	if len(res.Copies) != 1 || res.Copies[0] != filepath.Join(f.dir, "linked-dated.jpg") {
		t.Fatalf("copies = %v", res.Copies)
	}
	if got, ok := exifdate.FromFile(res.Copies[0]); !ok || got != "1955-07-01" {
		t.Errorf("copy EXIF = %q %v", got, ok)
	}
	if after, _ := os.ReadFile(f.linkedDatedPath); !bytes.Equal(after, f.linkedDatedBytes) {
		t.Error("an already dated linked photo's file was touched")
	}
	// the broken link: the record still gets its date, the failure is reported
	if m := f.media(t, f.linkedMissing); m.DateTaken != "1955-07-01" {
		t.Errorf("record of the broken link: %q", m.DateTaken)
	}
	if len(res.Failures) != 1 || !bytes.Contains([]byte(res.Failures[0]), []byte("gone")) {
		t.Errorf("failures = %v", res.Failures)
	}
}

func TestApplyBulkDatesOverwriteAndRelink(t *testing.T) {
	f := newBulkFixture(t)
	opts := bulkDateOptions{SetDate: "1931-12-03", WriteEXIF: true, SaveCopies: true, RelinkCopies: true}
	res := applyBulkDates(f.s, []int64{f.storedDated, f.linkedDated}, opts, func(int, string) {})
	if res.RecordsUpdated != 2 || res.StoredWritten != 1 || res.CopiesSaved != 1 || res.Relinked != 1 || res.FailureCount != 0 {
		t.Fatalf("result = %+v", res)
	}
	if m := f.media(t, f.storedDated); m.DateTaken != "1931-12-03" {
		t.Errorf("overwritten record: %q", m.DateTaken)
	} else if got, _ := exifdate.DateTaken(m.FullImage); got != "1931-12-03" {
		t.Errorf("overwritten EXIF: %q", got)
	}
	m := f.media(t, f.linkedDated)
	want := filepath.Join(f.dir, "linked-dated-already-dated.jpg")
	if m.ExternalPath != want || m.DateTaken != "1931-12-03" {
		t.Errorf("relinked record: %q, %q", m.ExternalPath, m.DateTaken)
	}
	if info, err := os.Stat(want); err != nil || m.FileSize != info.Size() {
		t.Errorf("relinked size %d, stat %v", m.FileSize, err)
	}
	if after, _ := os.ReadFile(f.linkedDatedPath); !bytes.Equal(after, f.linkedDatedBytes) {
		t.Error("the original of a relinked photo was modified")
	}
}

func TestApplyBulkDatesPartialAndKeepOwn(t *testing.T) {
	f := newBulkFixture(t)
	// A year-only date goes on the records but cannot go into EXIF
	res := applyBulkDates(f.s, []int64{f.storedPlain, f.linked}, bulkDateOptions{SetDate: "1955", WriteEXIF: true, SaveCopies: true}, func(int, string) {})
	if res.RecordsUpdated != 2 || res.StoredWritten != 0 || res.CopiesSaved != 0 {
		t.Errorf("partial: %+v", res)
	}
	if m := f.media(t, f.storedPlain); m.DateTaken != "1955" {
		t.Errorf("record = %q", m.DateTaken)
	} else if _, ok := exifdate.DateTaken(m.FullImage); ok {
		t.Error("a partial date must not be written to EXIF")
	}

	// Keep each photo's own date: only the complete ones are written
	g := newBulkFixture(t)
	res = applyBulkDates(g.s, g.ids(), bulkDateOptions{WriteEXIF: true, SaveCopies: true}, func(int, string) {})
	// storedDated (2001-02-03) and linkedDated (2010-10-10) qualify; "1960" is partial; the rest are undated
	if res.StoredWritten != 1 || res.CopiesSaved != 1 || res.Skipped != 6 {
		t.Errorf("keep own: %+v", res)
	}
	if got, _ := exifdate.DateTaken(g.media(t, g.storedDated).FullImage); got != "2001-02-03" {
		t.Errorf("EXIF = %q", got)
	}
	if m := g.media(t, g.storedDated); m.DateTaken != "2001-02-03" {
		t.Errorf("record changed: %q", m.DateTaken)
	}
}

func TestApplyBulkDatesIgnoresUnknownIDs(t *testing.T) {
	f := newBulkFixture(t)
	res := applyBulkDates(f.s, []int64{99999, f.storedPlain}, bulkDateOptions{SetDate: "1955-07-01"}, func(int, string) {})
	if res.RecordsUpdated != 1 || res.FailureCount != 1 {
		t.Errorf("result = %+v", res)
	}
}
