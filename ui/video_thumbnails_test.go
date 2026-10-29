package ui

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"genealogy/store"
)

func videoFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "internal", "videothumb", "testdata", "progressive_32x32.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPlaceholderThumbnailsAreStable(t *testing.T) {
	// refreshVideoThumbnails recognises an unchanged placeholder by comparing bytes
	a, b := createPlaceholderThumbnail("video"), createPlaceholderThumbnail("video")
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("the video placeholder must be identical every time it is made")
	}
	if bytes.Equal(a, createPlaceholderThumbnail("document")) {
		t.Error("video and document placeholders should differ")
	}
}

func TestThumbnailForNonImage(t *testing.T) {
	placeholder := createPlaceholderThumbnail("video")
	real := thumbnailForNonImage("video", videoFixture(t))
	if bytes.Equal(real, placeholder) {
		t.Fatal("a readable video should get its own frame, not the placeholder")
	}
	if img, _, err := image.Decode(bytes.NewReader(real)); err != nil || img.Bounds().Dx() != 32 {
		t.Errorf("thumbnail is not a usable image: %v", err)
	}
	if got := thumbnailForNonImage("video", []byte("this is not a video")); !bytes.Equal(got, placeholder) {
		t.Error("an unreadable video should fall back to the placeholder")
	}
	if got := thumbnailForNonImage("document", videoFixture(t)); !bytes.Equal(got, createPlaceholderThumbnail("document")) {
		t.Error("documents always get the document placeholder")
	}
}

func TestRefreshVideoThumbnails(t *testing.T) {
	s := newExportTestStore(t)
	dir := t.TempDir()
	placeholder := createPlaceholderThumbnail("video")
	fixture := videoFixture(t)
	add := func(m *store.Media) int64 {
		t.Helper()
		if m.MediaType == "" {
			m.MediaType = "video"
		}
		if m.Thumbnail == nil {
			m.Thumbnail = placeholder
		}
		if err := s.CreateMedia(m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	linkedPath := filepath.Join(dir, "clip.mov")
	writeFileT(t, linkedPath, fixture)

	stored := add(&store.Media{Title: "stored", MimeType: "video/mp4", FullImage: fixture})
	linked := add(&store.Media{Title: "linked", MimeType: "video/quicktime", IsExternal: true, ExternalPath: linkedPath})
	missing := add(&store.Media{Title: "missing", MimeType: "video/mp4", IsExternal: true, ExternalPath: filepath.Join(dir, "gone.mp4")})
	garbage := add(&store.Media{Title: "garbage", MimeType: "video/mp4", FullImage: []byte("not really a video")})
	already := add(&store.Media{Title: "already", MimeType: "video/mp4", FullImage: fixture, Thumbnail: []byte("custom-thumbnail")})
	doc := add(&store.Media{Title: "pdf", MediaType: "document", MimeType: "application/pdf", FullImage: []byte("%PDF")})

	var reports int
	res, err := refreshVideoThumbnails(s, func(int, int, string) { reports++ })
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 2 || res.AlreadyDone != 1 || res.Unsupported != 1 || len(res.Failed) != 1 {
		t.Errorf("result = %+v", res)
	}
	if reports == 0 {
		t.Error("no progress reported")
	}
	if len(res.Failed) == 1 && !strings.Contains(res.Failed[0], "missing") {
		t.Errorf("the failure should name the missing file: %v", res.Failed)
	}

	thumb := func(id int64) []byte {
		t.Helper()
		b, err := s.GetMediaThumbnail(id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, id := range []int64{stored, linked} {
		if got := thumb(id); bytes.Equal(got, placeholder) {
			t.Errorf("media %d still has the placeholder", id)
		} else if _, _, err := image.Decode(bytes.NewReader(got)); err != nil {
			t.Errorf("media %d thumbnail is not an image: %v", id, err)
		}
	}
	for _, id := range []int64{missing, garbage} {
		if !bytes.Equal(thumb(id), placeholder) {
			t.Errorf("media %d should keep the placeholder", id)
		}
	}
	if string(thumb(already)) != "custom-thumbnail" {
		t.Error("an existing thumbnail was replaced")
	}
	if !bytes.Equal(thumb(doc), placeholder) { // it was created with the video placeholder; documents must be left alone
		t.Error("a document's thumbnail was touched")
	}
	// the video itself is untouched
	if m, _ := s.GetMediaByID(stored); !bytes.Equal(m.FullImage, fixture) {
		t.Error("the stored video data changed")
	}

	// Running again changes nothing more
	again, err := refreshVideoThumbnails(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Updated != 0 || again.AlreadyDone != 3 {
		t.Errorf("second run = %+v", again)
	}
	if got := describeVideoThumbnails(res); !strings.Contains(got, "2 video thumbnail") || !strings.Contains(got, "HEVC") || !strings.Contains(got, "missing") {
		t.Errorf("summary text: %q", got)
	}
}
