package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

func TestFullISODate(t *testing.T) {
	good := map[string]string{"1925-06-15": "1925-06-15", " 1925-06-15 ": "1925-06-15", "2024-02-29": "2024-02-29"}
	for in, want := range good {
		if got, ok := fullISODate(in); !ok || got != want {
			t.Errorf("fullISODate(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "1925", "1925-06", "abt 1950", "1925-02-30", "2023-02-29", "15/06/1925", "1925-6-5", "3 DEC 1931"} {
		if got, ok := fullISODate(in); ok {
			t.Errorf("fullISODate(%q) should be rejected, got %q", in, got)
		}
	}
}

func TestIsJPEGMedia(t *testing.T) {
	cases := []struct {
		m    store.Media
		want bool
	}{
		{store.Media{MediaType: "image", MimeType: "image/jpeg"}, true},
		{store.Media{MediaType: "image", IsExternal: true, ExternalPath: "/x/A.JPG"}, true},
		{store.Media{MediaType: "image", MimeType: "image/png"}, false},
		{store.Media{MediaType: "video", MimeType: "image/jpeg"}, false},
		{store.Media{MediaType: "document", ExternalPath: "/x/a.jpg"}, false},
	}
	for i, c := range cases {
		if got := isJPEGMedia(&c.m); got != c.want {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}

func TestWriteDateIntoStoredPhoto(t *testing.T) {
	m := &store.Media{MediaType: "image", MimeType: "image/jpeg", FullImage: testJPEG(t, ""), FileSize: 1}
	before := len(m.FullImage)
	if err := writeDateIntoStoredPhoto(m, "1925-06-15"); err != nil {
		t.Fatal(err)
	}
	if got, ok := exifdate.DateTaken(m.FullImage); !ok || got != "1925-06-15" {
		t.Errorf("stored photo date = %q, %v", got, ok)
	}
	if m.FileSize != int64(len(m.FullImage)) || len(m.FullImage) <= before {
		t.Errorf("file size not updated: %d, image %d bytes", m.FileSize, len(m.FullImage))
	}

	// A photo that already has a date keeps its length
	dated := &store.Media{MediaType: "image", FullImage: testJPEG(t, "2001:02:03 10:00:00")}
	n := len(dated.FullImage)
	if err := writeDateIntoStoredPhoto(dated, "1931-12-03"); err != nil || len(dated.FullImage) != n {
		t.Errorf("patch in place: err %v, length %d -> %d", err, n, len(dated.FullImage))
	}

	if err := writeDateIntoStoredPhoto(&store.Media{IsExternal: true}, "1925-06-15"); err == nil {
		t.Error("linked photos must not be written through the stored-photo path")
	}
	if err := writeDateIntoStoredPhoto(&store.Media{}, "1925-06-15"); err == nil {
		t.Error("a record with no image data should fail")
	}
	notJPEG := &store.Media{FullImage: []byte("\x89PNG\r\n\x1a\nxxxx")}
	if err := writeDateIntoStoredPhoto(notJPEG, "1925-06-15"); err == nil || !bytes.HasPrefix(notJPEG.FullImage, []byte("\x89PNG")) {
		t.Error("non-JPEG should fail and be left unchanged")
	}
	if err := writeDateIntoStoredPhoto(&store.Media{FullImage: testJPEG(t, "")}, "1925"); err == nil {
		t.Error("partial date should be rejected")
	}
}

func TestDatedCopyPath(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "grandma.jpg")
	writeFileT(t, src, []byte("x"))
	if got, want := datedCopyPath(src), filepath.Join(dir, "grandma-dated.jpg"); got != want {
		t.Errorf("first = %q, want %q", got, want)
	}
	writeFileT(t, filepath.Join(dir, "grandma-dated.jpg"), []byte("x"))
	if got, want := datedCopyPath(src), filepath.Join(dir, "grandma-dated-2.jpg"); got != want {
		t.Errorf("second = %q, want %q", got, want)
	}
	writeFileT(t, filepath.Join(dir, "grandma-dated-2.jpg"), []byte("x"))
	if got, want := datedCopyPath(src), filepath.Join(dir, "grandma-dated-3.jpg"); got != want {
		t.Errorf("third = %q, want %q", got, want)
	}
}

func TestWriteDatedCopyNeverTouchesOriginal(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "scan.jpg")
	original := testJPEG(t, "")
	writeFileT(t, src, original)
	dst := datedCopyPath(src)

	if err := writeDatedCopy(src, dst, "1925-06-15"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(src)
	if !bytes.Equal(after, original) {
		t.Error("the original file was modified")
	}
	if got, ok := exifdate.FromFile(dst); !ok || got != "1925-06-15" {
		t.Errorf("copy date = %q, %v", got, ok)
	}

	// Refuses to overwrite the original or an existing copy, and leaves them intact
	if err := writeDatedCopy(src, src, "1925-06-15"); err == nil {
		t.Error("writing over the original must fail")
	}
	if after, _ := os.ReadFile(src); !bytes.Equal(after, original) {
		t.Error("the original changed after a refused overwrite")
	}
	firstCopy, _ := os.ReadFile(dst)
	if err := writeDatedCopy(src, dst, "1930-01-01"); err == nil {
		t.Error("writing over an existing copy must fail")
	}
	if again, _ := os.ReadFile(dst); !bytes.Equal(again, firstCopy) {
		t.Error("an existing copy was modified")
	}

	// Failures leave no half-written file behind
	missing := filepath.Join(dir, "nope.jpg")
	badDst := filepath.Join(dir, "bad-dated.jpg")
	if err := writeDatedCopy(missing, badDst, "1925-06-15"); err == nil {
		t.Error("missing source should fail")
	}
	writeFileT(t, filepath.Join(dir, "notjpeg.jpg"), []byte("not a jpeg"))
	if err := writeDatedCopy(filepath.Join(dir, "notjpeg.jpg"), badDst, "1925-06-15"); err == nil {
		t.Error("non-JPEG source should fail")
	}
	if _, err := os.Stat(badDst); !os.IsNotExist(err) {
		t.Error("a failed copy left a file behind")
	}
}
