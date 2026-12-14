package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"testing"
)

func testGIFJob() *gifJob {
	j := &gifJob{W: 400, H: 300, Zoom: 3, ShowHeat: true, ShowPaths: true}
	j.Base = image.NewRGBA(image.Rect(0, 0, j.W, j.H))
	draw.Draw(j.Base, j.Base.Bounds(), &image.Uniform{color.RGBA{R: 200, G: 220, B: 240, A: 255}}, image.Point{}, draw.Src)
	c := LatLngToTile(20, 0, j.Zoom)
	j.MinX, j.MinY = c.X-2, c.Y-2
	// Place (lat 20, lon 0) at the centre of the frame.
	px, py := j.project(20, 0)
	j.GridX, j.GridY = 200-px, 150-py
	mk := func(t MarkerType, date string, lat, lon float64) *MapMarker {
		return &MapMarker{Type: t, EventDate: date, Latitude: lat, Longitude: lon, PersonID: 1}
	}
	j.Markers = []*MapMarker{
		mk(MarkerBirth, "1 Jan 1900", 30, -20),
		mk(MarkerEvent, "1920", 20, 0),
		mk(MarkerDeath, "1 Jan 1950", 10, 20),
	}
	j.Years = gifYears(1900, 1950, gifMaxFrames)
	return j
}

func TestGifYears(t *testing.T) {
	if y := gifYears(1900, 1905, 75); len(y) != 6 || y[0] != 1900 || y[5] != 1905 {
		t.Errorf("short span: %v", y)
	}
	y := gifYears(1700, 2026, 75)
	if len(y) > 75 || y[0] != 1700 || y[len(y)-1] != 2026 {
		t.Errorf("long span: %d frames, %d..%d", len(y), y[0], y[len(y)-1])
	}
	for i := 1; i < len(y); i++ {
		if y[i] <= y[i-1] {
			t.Fatalf("years not increasing: %v", y)
		}
	}
	if y := gifYears(1950, 1950, 75); len(y) != 1 {
		t.Errorf("single year: %v", y)
	}
}

func TestGifDelay(t *testing.T) {
	if d := gifDelay(1); d != 80 {
		t.Errorf("1 frame: %d", d)
	}
	if d := gifDelay(75); d != 16 {
		t.Errorf("75 frames: %d", d)
	}
	if d := gifDelay(1000); d != 6 {
		t.Errorf("many frames: %d", d)
	}
}

func TestBuildPalette(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 2), uint8(y * 2), uint8((x + y)), 255})
		}
	}
	pal := buildPalette(256, img)
	if len(pal) == 0 || len(pal) > 256 {
		t.Fatalf("palette size %d", len(pal))
	}
	// Two flat colours must be reproduced exactly.
	flat := image.NewRGBA(image.Rect(0, 0, 10, 10))
	draw.Draw(flat, flat.Bounds(), &image.Uniform{color.RGBA{10, 20, 30, 255}}, image.Point{}, draw.Src)
	p2 := buildPalette(256, flat)
	if len(p2) != 1 {
		t.Errorf("single-colour image gave %d entries", len(p2))
	}
	idx := newPaletteIndexer(p2)
	if got := idx.index(10, 20, 30); got != 0 {
		t.Errorf("index %d", got)
	}
}

func TestGifEncode(t *testing.T) {
	j := testGIFJob()
	var last int
	g, err := j.encode(func(done, total int) bool { last = done; return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != len(j.Years) || last != len(j.Years) {
		t.Fatalf("frames %d, progress %d, years %d", len(g.Image), last, len(j.Years))
	}
	if g.Delay[len(g.Delay)-1] != 300 {
		t.Errorf("final frame should hold, delay %d", g.Delay[len(g.Delay)-1])
	}

	// Round-trip through the encoder.
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	back, err := gif.DecodeAll(&buf)
	if err != nil || len(back.Image) != len(g.Image) {
		t.Fatalf("decode: %v, %d frames", err, len(back.Image))
	}

	// The first frame (1900) must differ from the last (1950): events and paths appear.
	if bytes.Equal(g.Image[0].Pix, g.Image[len(g.Image)-1].Pix) {
		t.Error("first and last frames are identical - nothing animates")
	}
}

func TestGifEncodeCancel(t *testing.T) {
	j := testGIFJob()
	_, err := j.encode(func(done, total int) bool { return false })
	if err != errGIFCancelled {
		t.Errorf("want errGIFCancelled, got %v", err)
	}
}

func TestGifFrameHidesFutureEvents(t *testing.T) {
	j := testGIFJob()
	before := j.renderFrame(1900) // birth only
	after := j.renderFrame(1950)
	// Death marker (10,20) appears only in the later frame.
	x, y := j.project(10, 20)
	b := before.RGBAAt(round(x), round(y))
	a := after.RGBAAt(round(x), round(y))
	if b == a {
		t.Errorf("death marker pixel unchanged between years: %v", b)
	}
}

// A view bigger than the size caps must be scaled down whole, not cropped.
func TestGIFOutputFrameScalesWholeView(t *testing.T) {
	j := &gifJob{W: 2560, H: 1400, OutW: 1280, OutH: 700}
	src := image.NewRGBA(image.Rect(0, 0, j.W, j.H))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+3] = 255, 255 // solid red
	}
	// mark the far bottom-right corner: it must survive in the output
	for y := j.H - 20; y < j.H; y++ {
		for x := j.W - 20; x < j.W; x++ {
			src.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	out := j.outputFrame(src, 1900)
	if out.Bounds().Dx() != 1280 || out.Bounds().Dy() != 700 {
		t.Fatalf("output size = %v, want 1280x700", out.Bounds())
	}
	if c := out.RGBAAt(1275, 695); c.B < 200 || c.R > 60 {
		t.Errorf("bottom-right corner lost in scaling: %v", c)
	}
}
