package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

func TestMediaFileExtension(t *testing.T) {
	cases := []struct {
		m    store.Media
		want string
	}{
		{store.Media{MimeType: "image/jpeg"}, ".jpg"},
		{store.Media{MimeType: "IMAGE/PNG"}, ".png"},
		{store.Media{MimeType: "application/pdf"}, ".pdf"},
		{store.Media{MimeType: "video/quicktime"}, ".mov"},
		{store.Media{MimeType: "application/octet-stream", ExternalPath: "/x/Photo.TIFF"}, ".tiff"},
		{store.Media{MimeType: "application/octet-stream", Title: "scan.bmp"}, ".bmp"},
		{store.Media{MimeType: "application/octet-stream", Title: "no extension"}, ""},
	}
	for i, c := range cases {
		if got := mediaFileExtension(&c.m); got != c.want {
			t.Errorf("case %d: got %q, want %q", i, got, c.want)
		}
	}
}

func TestSuggestedMediaFileName(t *testing.T) {
	cases := []struct {
		m    store.Media
		want string
	}{
		{store.Media{Title: "Dad-1955", MimeType: "image/jpeg"}, "Dad-1955.jpg"},
		{store.Media{Title: "Dad-1955.jpg", MimeType: "image/jpeg"}, "Dad-1955.jpg"},
		{store.Media{Title: "Dad-1955.JPG", MimeType: "image/jpeg"}, "Dad-1955.JPG"},
		{store.Media{Title: "Wedding: 1955/06/15?", MimeType: "image/png"}, "Wedding_ 1955_06_15_.png"},
		{store.Media{Title: "  ..  ", MimeType: "application/pdf"}, "media.pdf"},
		{store.Media{Title: "", MimeType: "image/gif"}, "media.gif"},
	}
	for i, c := range cases {
		if got := suggestedMediaFileName(&c.m); got != c.want {
			t.Errorf("case %d: got %q, want %q", i, got, c.want)
		}
	}
}

func TestMediaFileBytes(t *testing.T) {
	if data, err := mediaFileBytes(&store.Media{FullImage: []byte("abc")}); err != nil || string(data) != "abc" {
		t.Errorf("stored: %q, %v", data, err)
	}
	if _, err := mediaFileBytes(&store.Media{}); err == nil {
		t.Error("stored item with no data should fail")
	}
	path := filepath.Join(t.TempDir(), "p.jpg")
	writeFileT(t, path, []byte("linked"))
	if data, err := mediaFileBytes(&store.Media{IsExternal: true, ExternalPath: path}); err != nil || string(data) != "linked" {
		t.Errorf("external: %q, %v", data, err)
	}
	if _, err := mediaFileBytes(&store.Media{IsExternal: true, ExternalPath: path + ".gone"}); err == nil {
		t.Error("missing linked file should fail")
	}
}

func TestExifInfoText(t *testing.T) {
	dated := testJPEG(t, "1955:01:01 00:00:00")
	if got := exifInfoText(&store.Media{MediaType: "image", MimeType: "image/jpeg", FullImage: dated}); got != " | EXIF date: 1955-01-01" {
		t.Errorf("stored: %q", got)
	}
	if got := exifInfoText(&store.Media{MediaType: "image", MimeType: "image/jpeg", FullImage: testJPEG(t, "")}); got != "" {
		t.Errorf("no EXIF should give nothing, got %q", got)
	}
	if got := exifInfoText(&store.Media{MediaType: "image", MimeType: "image/png", FullImage: dated}); got != "" {
		t.Errorf("non-JPEG should give nothing, got %q", got)
	}
	path := filepath.Join(t.TempDir(), "p.jpg")
	writeFileT(t, path, dated)
	if got := exifInfoText(&store.Media{MediaType: "image", IsExternal: true, ExternalPath: path}); got != " | EXIF date: 1955-01-01" {
		t.Errorf("external: %q", got)
	}
}

func TestDescribeSavedMedia(t *testing.T) {
	m := &store.Media{}
	withDate := describeSavedMedia(m, testJPEG(t, "1955:01:01 00:00:00"), "/tmp/Dad.jpg")
	if !strings.Contains(withDate, "/tmp/Dad.jpg") || !strings.Contains(withDate, "EXIF date taken in this file: 1955-01-01") {
		t.Errorf("with date: %q", withDate)
	}
	if got := describeSavedMedia(m, testJPEG(t, ""), "/tmp/Dad.JPEG"); !strings.Contains(got, "no EXIF date taken") {
		t.Errorf("without date: %q", got)
	}
	if got := describeSavedMedia(m, []byte("%PDF"), "/tmp/doc.pdf"); strings.Contains(got, "EXIF") {
		t.Errorf("non-image should not mention EXIF: %q", got)
	}
}

// Replays the whole flow: a scan with no EXIF is stored in the database, its date is
// written into the stored photo, saved, reloaded, and extracted again.
func TestStoredPhotoExifSurvivesDatabaseRoundTrip(t *testing.T) {
	s := newExportTestStore(t)
	original := testJPEG(t, "")
	m := &store.Media{Title: "Dad-1955", MediaType: "image", MimeType: "image/jpeg", FullImage: original, FileSize: int64(len(original))}
	if err := s.CreateMedia(m); err != nil {
		t.Fatal(err)
	}

	loaded, err := s.GetMediaByID(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	loaded.DateTaken = "1955-01-01"
	if err := writeDateIntoStoredPhoto(loaded, "1955-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateMedia(loaded); err != nil {
		t.Fatal(err)
	}

	reloaded, err := s.GetMediaByID(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := mediaFileBytes(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := exifdate.DateTaken(data); !ok || got != "1955-01-01" {
		t.Errorf("EXIF date after the database round trip = %q, %v", got, ok)
	}
	if reloaded.FileSize != int64(len(data)) || reloaded.DateTaken != "1955-01-01" {
		t.Errorf("record not updated: size %d vs %d, date %q", reloaded.FileSize, len(data), reloaded.DateTaken)
	}
	if got := exifInfoText(reloaded); got != " | EXIF date: 1955-01-01" {
		t.Errorf("viewer text = %q", got)
	}
	if suggestedMediaFileName(reloaded) != "Dad-1955.jpg" {
		t.Errorf("suggested name = %q", suggestedMediaFileName(reloaded))
	}
	// The extracted file is a real, readable image
	out := filepath.Join(t.TempDir(), suggestedMediaFileName(reloaded))
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := exifdate.FromFile(out); !ok || got != "1955-01-01" {
		t.Errorf("EXIF date in the extracted file = %q, %v", got, ok)
	}
}

func TestVideoExtensions(t *testing.T) {
	for _, ext := range []string{".mp4", ".MP4", ".m4v", ".M4V", ".mov", ".MOV"} {
		if !isVideoExt(ext) {
			t.Errorf("%s should count as a video", ext)
		}
	}
	for _, ext := range []string{"", ".jpg", ".pdf", ".avi", ".mkv", "m4v"} {
		if isVideoExt(ext) {
			t.Errorf("%q should not count as a video here", ext)
		}
	}
	// the same extension must map to a type and back, so a saved copy keeps its name
	for ext, mime := range map[string]string{".mp4": "video/mp4", ".m4v": "video/x-m4v", ".mov": "video/quicktime"} {
		if got := getMimeType("clip" + ext); got != mime {
			t.Errorf("getMimeType(%s) = %q, want %q", ext, got, mime)
		}
		if got := mediaFileExtension(&store.Media{MimeType: mime}); got != ext {
			t.Errorf("mediaFileExtension(%s) = %q, want %q", mime, got, ext)
		}
	}
	if got := suggestedMediaFileName(&store.Media{Title: "Video", MimeType: "video/x-m4v"}); got != "Video.m4v" {
		t.Errorf("suggested name = %q", got)
	}
}
