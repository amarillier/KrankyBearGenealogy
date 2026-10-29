package videothumb

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// varied reports whether the image has more than one colour (a real picture, not a blank).
func varied(img image.Image) bool {
	b := img.Bounds()
	first := color.RGBAModel.Convert(img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.RGBAModel.Convert(img.At(x, y)) != first {
				return true
			}
		}
	}
	return false
}

func TestFrameFromProgressiveFixture(t *testing.T) {
	img, err := Frame(bytes.NewReader(fixture(t, "progressive_32x32.mp4")), 150)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("size = %v, want 32x32 (smaller than the box, so not enlarged)", b)
	}
}

// Fragmented MP4 (the streaming layout) is not supported: it must say so cleanly.
func TestFragmentedMP4IsUnsupported(t *testing.T) {
	if _, err := Frame(bytes.NewReader(fixture(t, "avc_1idr_1p.mp4")), 150); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}

func TestThumbnailIsAJPEGThatFits(t *testing.T) {
	data := fixture(t, "progressive_32x32.mp4")
	jpg, err := Thumbnail(bytes.NewReader(data), 16)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatalf("not a valid JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 16 || b.Dy() != 16 {
		t.Errorf("thumbnail %v, want 16x16", b)
	}
	if _, err := Frame(bytes.NewReader(data), 0); err == nil {
		t.Error("maxDim 0 should be rejected")
	}
}

func TestUnsupportedAndBrokenInput(t *testing.T) {
	good := fixture(t, "progressive_32x32.mp4")

	// not video at all
	for _, data := range [][]byte{nil, []byte("hello"), []byte("\x89PNG\r\n\x1a\n" + "not a video"), bytes.Repeat([]byte{0}, 4096)} {
		if _, err := Frame(bytes.NewReader(data), 150); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%.12q: err = %v, want ErrUnsupported", data, err)
		}
	}
	// the same file relabelled as HEVC: must be refused, not mis-decoded
	hevc := bytes.ReplaceAll(good, []byte("avc1"), []byte("hvc1"))
	hevc = bytes.ReplaceAll(hevc, []byte("avcC"), []byte("hvcC"))
	if bytes.Equal(hevc, good) {
		t.Fatal("fixture has no avc1/avcC to relabel")
	}
	if _, err := Frame(bytes.NewReader(hevc), 150); !errors.Is(err, ErrUnsupported) {
		t.Errorf("HEVC-labelled file: err = %v, want ErrUnsupported", err)
	}
}

// A damaged file must give an error or a picture, never a crash or a hang.
func TestDamagedFilesNeverPanic(t *testing.T) {
	for _, name := range []string{"progressive_32x32.mp4", "avc_1idr_1p.mp4"} { // progressive and fragmented
		good := fixture(t, name)
		for i := 0; i < len(good); i += max(1, len(good)/400) { // truncations
			Frame(bytes.NewReader(good[:i]), 150)
		}
		rng := rand.New(rand.NewSource(11))
		for i := 0; i < 3000; i++ {
			d := append([]byte(nil), good...)
			for j := 0; j < 1+rng.Intn(8); j++ {
				d[rng.Intn(len(d))] = byte(rng.Intn(256))
			}
			Frame(bytes.NewReader(d), 150)
		}
	}
}

func TestOrientationOf(t *testing.T) {
	const one = 65536
	m := func(a, b, c, d int32) [9]int32 { return [9]int32{a, b, 0, c, d, 0, 0, 0, 1 << 30} }
	cases := []struct {
		name string
		m    [9]int32
		want orientation
	}{
		{"none", m(one, 0, 0, one), identity},
		{"iPhone portrait: 90 clockwise", m(0, one, -one, 0), orientation{0, 1, -1, 0}},
		{"180", m(-one, 0, 0, -one), orientation{-1, 0, 0, -1}},
		{"270 clockwise", m(0, -one, one, 0), orientation{0, -1, 1, 0}},
		{"mirror left-right", m(-one, 0, 0, one), orientation{-1, 0, 0, 1}},
		{"mirror top-bottom", m(one, 0, 0, -one), orientation{1, 0, 0, -1}},
		{"transpose (what VLC wrote)", m(0, one, one, 0), orientation{0, 1, 1, 0}},
		{"anti-transpose", m(0, -one, -one, 0), orientation{0, -1, -1, 0}},
		{"all zero", [9]int32{}, identity},
		{"scaling is not an orientation", m(2*one, 0, 0, 2*one), identity},
		{"shear is not an orientation", m(one, one, 0, one), identity},
		{"rounding noise is tolerated", m(60, 65500, -65530, 12), orientation{0, 1, -1, 0}},
	}
	for _, c := range cases {
		if got := orientationOf(c.m); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestOrientationApply(t *testing.T) {
	// 3 wide x 2 high:   A B C
	//                    D E F
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i, v := range []uint8{'A', 'B', 'C', 'D', 'E', 'F'} {
		img.SetRGBA(i%3, i/3, color.RGBA{R: v, A: 255})
	}
	read := func(im *image.RGBA) string {
		var s []byte
		for y := 0; y < im.Bounds().Dy(); y++ {
			for x := 0; x < im.Bounds().Dx(); x++ {
				s = append(s, im.RGBAAt(x, y).R)
			}
			s = append(s, '/')
		}
		return string(s)
	}
	const one = 65536
	m := func(a, b, c, d int32) [9]int32 { return [9]int32{a, b, 0, c, d, 0, 0, 0, 1 << 30} }
	cases := map[string]struct {
		m    [9]int32
		want string
	}{
		"none":              {m(one, 0, 0, one), "ABC/DEF/"},
		"90 clockwise":      {m(0, one, -one, 0), "DA/EB/FC/"}, // the left column becomes the top row
		"180":               {m(-one, 0, 0, -one), "FED/CBA/"},
		"270 clockwise":     {m(0, -one, one, 0), "CF/BE/AD/"},
		"mirror left-right": {m(-one, 0, 0, one), "CBA/FED/"},
		"mirror top-bottom": {m(one, 0, 0, -one), "DEF/ABC/"},
		"transpose":         {m(0, one, one, 0), "AD/BE/CF/"}, // the top row becomes the left column
		"anti-transpose":    {m(0, -one, -one, 0), "FC/EB/DA/"},
	}
	for name, c := range cases {
		if got := read(orientationOf(c.m).apply(img)); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

// Real videos from data/test (git-ignored, so skipped on a fresh checkout).
func TestRealVideosFromTestFolder(t *testing.T) {
	var files []string
	for _, pattern := range []string{"*.mov", "*.MOV", "*.mp4", "*.MP4", "*.m4v", "*.M4V"} {
		m, _ := filepath.Glob(filepath.Join("..", "..", "data", "test", pattern))
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Skip("no videos in data/test")
	}
	for _, f := range files {
		r, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		img, err := Frame(r, 300)
		r.Close()
		if errors.Is(err, ErrUnsupported) {
			t.Logf("%s: not supported (%v)", filepath.Base(f), err)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		if !varied(img) {
			t.Errorf("%s: the thumbnail is a single flat colour", filepath.Base(f))
		}
		b := img.Bounds()
		t.Logf("%s: thumbnail %dx%d", filepath.Base(f), b.Dx(), b.Dy())
		if max(b.Dx(), b.Dy()) > 300 {
			t.Errorf("%s: %v larger than requested", filepath.Base(f), b)
		}
	}
}
