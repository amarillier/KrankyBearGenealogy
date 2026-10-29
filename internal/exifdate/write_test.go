package exifdate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func plainJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withJFIF inserts a JFIF APP0 segment straight after SOI, as most cameras and editors do.
func withJFIF(data []byte) []byte {
	jfif := []byte{0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0}
	return append(append(append([]byte{}, data[:2]...), jfif...), data[2:]...)
}

func pixels(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("image no longer decodes: %v", err)
	}
	return img
}

func sameImage(t *testing.T, a, b []byte) {
	t.Helper()
	ia, ib := pixels(t, a), pixels(t, b)
	if ia.Bounds() != ib.Bounds() {
		t.Fatalf("bounds changed: %v -> %v", ia.Bounds(), ib.Bounds())
	}
	for x := 0; x < ia.Bounds().Dx(); x++ {
		for y := 0; y < ia.Bounds().Dy(); y++ {
			if ia.At(x, y) != ib.At(x, y) {
				t.Fatalf("pixel (%d,%d) changed", x, y)
			}
		}
	}
}

func TestSetDateInsertsExifWhenNone(t *testing.T) {
	for name, src := range map[string][]byte{"bare": plainJPEG(t), "jfif": withJFIF(plainJPEG(t))} {
		out, err := SetDate(src, "1925-06-15")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, ok := DateTaken(out); !ok || got != "1925-06-15" {
			t.Errorf("%s: read back %q, %v", name, got, ok)
		}
		sameImage(t, src, out)
		if !bytes.HasPrefix(out, []byte{0xFF, 0xD8}) {
			t.Errorf("%s: lost SOI marker", name)
		}
		if name == "jfif" && !bytes.HasPrefix(out[2:], []byte{0xFF, 0xE0}) {
			t.Error("jfif: Exif segment should come after the JFIF header, not before it")
		}
		// Setting it again must overwrite in place, not add a second block
		again, err := SetDate(out, "1930-01-02")
		if err != nil || len(again) != len(out) {
			t.Fatalf("%s: second set: len %d vs %d, err %v", name, len(again), len(out), err)
		}
		if got, _ := DateTaken(again); got != "1930-01-02" {
			t.Errorf("%s: second set read back %q", name, got)
		}
	}
}

func TestSetDatePatchesInPlace(t *testing.T) {
	orig := entry{tag: tagDateTimeOriginal, typ: 2, value: "2019:07:04 14:03:22"}
	digi := entry{tag: tagDateTimeDigitized, typ: 2, value: "2001:01:02 03:04:05"}
	mod := entry{tag: tagDateTime, typ: 2, value: "2021:12:25 08:00:00"}
	for name, order := range map[string]binary.ByteOrder{"little": binary.LittleEndian, "big": binary.BigEndian} {
		src := buildJPEG(order, []entry{mod}, []entry{digi, orig})
		out, err := SetDate(src, "1925-06-15")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(out) != len(src) {
			t.Errorf("%s: length changed %d -> %d", name, len(src), len(out))
		}
		if got, _ := DateTaken(out); got != "1925-06-15" {
			t.Errorf("%s: read back %q", name, got)
		}
		for _, keep := range []string{"1925:06:15 14:03:22", "2001:01:02 03:04:05", "2021:12:25 08:00:00"} {
			if !bytes.Contains(out, []byte(keep)) {
				t.Errorf("%s: expected %q to survive in the file", name, keep)
			}
		}
		if bytes.Contains(out, []byte("2019:07:04")) {
			t.Errorf("%s: old date still present", name)
		}
		if bytes.Equal(out, src) {
			t.Errorf("%s: file unchanged", name)
		}
	}
}

func TestSetDateFixesBlankTime(t *testing.T) {
	src := buildJPEG(binary.BigEndian, nil, []entry{{tag: tagDateTimeOriginal, typ: 2, value: "0000:00:00 99:99:99"}})
	out, err := SetDate(src, "1925-06-15")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("1925:06:15 00:00:00")) {
		t.Error("invalid time of day should become 00:00:00")
	}
}

func TestSetDateNeedsDateTag(t *testing.T) {
	src := buildJPEG(binary.LittleEndian, []entry{{tag: tagDateTime, typ: 2, value: "2021:12:25 08:00:00"}}, nil)
	if _, err := SetDate(src, "1925-06-15"); !errors.Is(err, ErrNoDateTag) {
		t.Errorf("err = %v, want ErrNoDateTag", err)
	}
}

func TestSetDateRejectsBadInput(t *testing.T) {
	jpg := plainJPEG(t)
	for _, date := range []string{"", "1925", "1925-06", "1925-02-30", "1925/06/15", "June 1925", "0000-00-00", "1700-01-01"} {
		if _, err := SetDate(jpg, date); err == nil {
			t.Errorf("date %q should be rejected", date)
		}
	}
	if _, err := SetDate([]byte("\x89PNG\r\n\x1a\nxxxx"), "1925-06-15"); !errors.Is(err, ErrNotJPEG) {
		t.Errorf("PNG: err = %v, want ErrNotJPEG", err)
	}
	if _, err := SetDate(nil, "1925-06-15"); err == nil {
		t.Error("empty input should fail")
	}
}

func TestSetDateNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	base := buildJPEG(binary.LittleEndian, []entry{{tag: tagDateTime, typ: 2, value: "2021:12:25 08:00:00"}},
		[]entry{{tag: tagDateTimeOriginal, typ: 2, value: "2019:07:04 14:03:22"}})
	bare := plainJPEG(t)
	for i := 0; i < 20000; i++ {
		src := base
		if i%3 == 0 {
			src = bare
		}
		d := append([]byte(nil), src...)
		for j := 0; j < 1+rng.Intn(6); j++ {
			d[rng.Intn(len(d))] = byte(rng.Intn(256))
		}
		SetDate(d, "1925-06-15")
	}
	for i := 0; i < len(base); i++ { // every truncation
		SetDate(base[:i], "1925-06-15")
	}
}

// Runs against real photos when ../../data/test has any (it is git-ignored, so
// this is skipped on a fresh checkout). The image data must come through
// byte-for-byte, and the date must read back.
func TestSetDateRealFiles(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "data", "test", "*.[jJ][pP]*[gG]"))
	if len(files) == 0 {
		t.Skip("no sample photos in data/test")
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out, err := SetDate(src, "1931-12-03")
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		if got, ok := DateTaken(out); !ok || got != "1931-12-03" {
			t.Errorf("%s: read back %q", filepath.Base(f), got)
		}
		// Everything from the start-of-scan marker on is the image: it must be identical
		sos := func(b []byte) []byte {
			i := bytes.Index(b, []byte{0xFF, 0xDA})
			if i < 0 {
				return nil
			}
			return b[i:]
		}
		if !bytes.Equal(sos(src), sos(out)) {
			t.Errorf("%s: image data changed", filepath.Base(f))
		}
		if len(out) != len(src) {
			t.Logf("%s: length %d -> %d", filepath.Base(f), len(src), len(out))
		}
		sameImage(t, src, out)
	}
}
