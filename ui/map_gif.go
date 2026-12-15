package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/fixed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

const (
	gifMaxWidth  = 1280 // frame size cap; keeps file size and memory reasonable
	gifMaxHeight = 800
	gifMaxFrames = 75
)

// gifJob holds everything needed to render the timeline animation off-screen.
// It is a snapshot taken on the UI thread, so rendering can run in the
// background while the map stays usable.
type gifJob struct {
	W, H         int          // size of the area rendered (the whole visible map)
	OutW, OutH   int          // size of the saved frames (W x H scaled down to fit the caps; 0 = same)
	Zoom         int
	MinX, MinY   int          // tile grid origin
	GridX, GridY float64      // pixel position of that origin
	Markers      []*MapMarker // already filtered by event type, every year
	ShowHeat     bool
	ShowPaths    bool
	Branches     *branchSet // colour pins and journeys by branch; nil when off
	Years        []int
	Base         *image.RGBA // map tiles only
}

// gifYears picks the years to render: every year when the span is short,
// otherwise evenly spaced so there are at most maxFrames frames, always
// ending on the last year.
func gifYears(minYear, maxYear, maxFrames int) []int {
	if maxYear <= minYear {
		return []int{maxYear}
	}
	span := maxYear - minYear
	step := 1
	if span+1 > maxFrames {
		step = (span + maxFrames - 2) / (maxFrames - 1)
	}
	var years []int
	for y := minYear; y < maxYear; y += step {
		years = append(years, y)
	}
	return append(years, maxYear)
}

// gifDelay returns the per-frame delay in hundredths of a second so a whole
// run lasts roughly 12 seconds, within sensible limits.
func gifDelay(frames int) int {
	if frames < 1 {
		frames = 1
	}
	d := 1200 / frames
	if d < 6 {
		d = 6
	}
	if d > 80 {
		d = 80
	}
	return d
}

// project converts a lat/lng to a pixel position in the job's frame.
func (j *gifJob) project(lat, lng float64) (float64, float64) {
	const tileSize = 256
	tc := LatLngToTile(lat, lng, j.Zoom)
	off := latLngToTilePixelOffset(lat, lng, j.Zoom)
	return j.GridX + float64((tc.X-j.MinX)*tileSize) + float64(off.X),
		j.GridY + float64((tc.Y-j.MinY)*tileSize) + float64(off.Y)
}

// renderFrame draws the map as it looked at the end of the given year: the
// events so far, a heat map of them, and every journey grown to that point.
func (j *gifJob) renderFrame(year int) *image.RGBA {
	img := image.NewRGBA(j.Base.Bounds())
	copy(img.Pix, j.Base.Pix)

	var visible []*MapMarker
	for _, m := range j.Markers {
		if y := extractYearFromDate(m.EventDate); y > 100 && y > year {
			continue // not yet happened
		}
		visible = append(visible, m)
	}

	if j.ShowHeat && len(visible) > 0 {
		pts := make([]heatPoint, 0, len(visible))
		for _, m := range visible {
			x, y := j.project(m.Latitude, m.Longitude)
			pts = append(pts, heatPoint{X: x, Y: y})
		}
		draw.Draw(img, img.Bounds(), renderHeatmap(pts, j.W, j.H, heatRadiusFor(j.W)), image.Point{}, draw.Over)
	}

	if j.ShowPaths {
		for _, leg := range buildPathLegsColoured(j.Markers, year, j.project, j.Branches.colourFn()) {
			leg.Col.A = 255 // drawMapLine writes pixels directly, so use a plain opaque colour
			drawMapLine(img, round(leg.X0), round(leg.Y0), round(leg.X1), round(leg.Y1), leg.Col)
			if leg.Arrow {
				for _, wing := range arrowWings(leg) {
					drawMapLine(img, round(leg.X1), round(leg.Y1), round(wing[0]), round(wing[1]), leg.Col)
				}
			}
		}
	}

	border := color.RGBA{A: 255}
	for _, m := range visible {
		x, y := j.project(m.Latitude, m.Longitude)
		pin := getMapMarkerColor(m.Type)
		if j.Branches.Active() {
			pin = j.Branches.ColourFor(m.PersonID)
		}
		drawMapFilledCircle(img, round(x), round(y), 7, pin)
		drawMapCircle(img, round(x), round(y), 7, border)
	}

	return img
}

// outputFrame scales a rendered frame down to the output size (if needed) and
// stamps the year on it.
func (j *gifJob) outputFrame(frame *image.RGBA, year int) *image.RGBA {
	out := frame
	if j.OutW > 0 && j.OutH > 0 && (j.OutW != j.W || j.OutH != j.H) {
		out = image.NewRGBA(image.Rect(0, 0, j.OutW, j.OutH))
		xdraw.CatmullRom.Scale(out, out.Bounds(), frame, frame.Bounds(), xdraw.Src, nil)
	}
	drawYearLabel(out, strconv.Itoa(year))
	drawBranchLegend(out, j.Branches.Legend())
	return out
}

func round(v float64) int {
	if v < 0 {
		return int(v - 0.5)
	}
	return int(v + 0.5)
}

// drawYearLabel stamps the year in large text at the top-left of the frame.
func drawYearLabel(dst *image.RGBA, text string) {
	const scale = 3
	face := basicfont.Face7x13
	w := font.MeasureString(face, text).Ceil() + 8
	h := 13 + 6
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(small, small.Bounds(), &image.Uniform{color.RGBA{255, 255, 255, 255}}, image.Point{}, draw.Src)
	d := font.Drawer{
		Dst:  small,
		Src:  image.NewUniform(color.RGBA{0, 0, 0, 255}),
		Face: face,
		Dot:  fixed.P(4, 13),
	}
	d.DrawString(text)

	const ox, oy = 12, 12
	b := dst.Bounds()
	for y := 0; y < h*scale; y++ {
		for x := 0; x < w*scale; x++ {
			dx, dy := ox+x, oy+y
			if dx >= b.Max.X || dy >= b.Max.Y {
				continue
			}
			// Mostly opaque, so the map shows faintly through the label.
			sp, dp := small.RGBAAt(x/scale, y/scale), dst.RGBAAt(dx, dy)
			dst.SetRGBA(dx, dy, color.RGBA{
				R: uint8((int(sp.R)*8 + int(dp.R)*2) / 10),
				G: uint8((int(sp.G)*8 + int(dp.G)*2) / 10),
				B: uint8((int(sp.B)*8 + int(dp.B)*2) / 10),
				A: 255,
			})
		}
	}
}

// buildPalette reduces the colours of the given images to at most n with
// median cut, weighted by how often each colour occurs. GIF frames share this
// one palette, which avoids flicker between frames and keeps the file small.
func buildPalette(n int, imgs ...*image.RGBA) color.Palette {
	counts := map[uint32]int{}
	for _, img := range imgs {
		for i := 0; i+3 < len(img.Pix); i += 4 {
			counts[uint32(img.Pix[i])<<16|uint32(img.Pix[i+1])<<8|uint32(img.Pix[i+2])]++
		}
	}
	type entry struct {
		rgb   uint32
		count int
	}
	all := make([]entry, 0, len(counts))
	for c, k := range counts {
		all = append(all, entry{c, k})
	}
	if len(all) == 0 {
		return color.Palette{color.RGBA{A: 255}}
	}
	channel := func(e entry, ch int) int { return int(e.rgb >> (16 - 8*uint(ch)) & 0xff) }

	boxes := [][]entry{all}
	for len(boxes) < n {
		// Split the box holding the most pixels that still has several colours.
		best, bestWeight := -1, 0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			w := 0
			for _, e := range b {
				w += e.count
			}
			if w > bestWeight {
				best, bestWeight = i, w
			}
		}
		if best < 0 {
			break
		}
		b := boxes[best]

		// Split along the channel with the widest range, at the weighted median.
		widest, widestRange := 0, -1
		for ch := 0; ch < 3; ch++ {
			lo, hi := 255, 0
			for _, e := range b {
				v := channel(e, ch)
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
			}
			if hi-lo > widestRange {
				widest, widestRange = ch, hi-lo
			}
		}
		sort.Slice(b, func(x, y int) bool { return channel(b[x], widest) < channel(b[y], widest) })
		half, run, cut := bestWeight/2, 0, 0
		for i, e := range b {
			run += e.count
			if run >= half {
				cut = i + 1
				break
			}
		}
		if cut <= 0 || cut >= len(b) {
			cut = len(b) / 2
		}
		boxes[best] = b[:cut]
		boxes = append(boxes, b[cut:])
	}

	pal := make(color.Palette, 0, len(boxes))
	for _, b := range boxes {
		var r, g, bl, total int
		for _, e := range b {
			r += channel(e, 0) * e.count
			g += channel(e, 1) * e.count
			bl += channel(e, 2) * e.count
			total += e.count
		}
		if total == 0 {
			continue
		}
		pal = append(pal, color.RGBA{uint8(r / total), uint8(g / total), uint8(bl / total), 255})
	}
	return pal
}

// paletteIndexer maps RGB colours to their nearest palette entry, caching
// results by the top 5 bits of each channel so a whole frame is quick.
type paletteIndexer struct {
	pal   color.Palette
	cache [32768]int16
}

func newPaletteIndexer(pal color.Palette) *paletteIndexer {
	pi := &paletteIndexer{pal: pal}
	for i := range pi.cache {
		pi.cache[i] = -1
	}
	return pi
}

func (pi *paletteIndexer) index(r, g, b uint8) uint8 {
	key := int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3)
	if v := pi.cache[key]; v >= 0 {
		return uint8(v)
	}
	best, bestDist := 0, 1<<30
	for i, c := range pi.pal {
		pr, pg, pb, _ := c.RGBA()
		dr, dg, db := int(r)-int(pr>>8), int(g)-int(pg>>8), int(b)-int(pb>>8)
		if d := dr*dr + dg*dg + db*db; d < bestDist {
			best, bestDist = i, d
		}
	}
	pi.cache[key] = int16(best)
	return uint8(best)
}

// toPaletted converts a rendered frame to the shared palette.
func (pi *paletteIndexer) toPaletted(src *image.RGBA) *image.Paletted {
	dst := image.NewPaletted(src.Bounds(), pi.pal)
	for i, j := 0, 0; i+3 < len(src.Pix); i, j = i+4, j+1 {
		dst.Pix[j] = pi.index(src.Pix[i], src.Pix[i+1], src.Pix[i+2])
	}
	return dst
}

// errGIFCancelled is returned when the user cancels the export.
var errGIFCancelled = errors.New("export cancelled")

// encode renders every frame and assembles the animated GIF. progress is
// called after each frame with (done, total); returning false cancels.
func (j *gifJob) encode(progress func(done, total int) bool) (*gif.GIF, error) {
	if len(j.Years) == 0 {
		return nil, errors.New("no years to animate")
	}
	total := len(j.Years)

	// One palette for all frames, sampled from the first, middle and last
	// frames (which between them contain every overlay colour).
	samples := []*image.RGBA{
		j.outputFrame(j.renderFrame(j.Years[0]), j.Years[0]),
		j.outputFrame(j.renderFrame(j.Years[total/2]), j.Years[total/2]),
		j.outputFrame(j.renderFrame(j.Years[total-1]), j.Years[total-1]),
	}
	indexer := newPaletteIndexer(buildPalette(256, samples...))

	out := &gif.GIF{LoopCount: 0}
	delay := gifDelay(total)
	for i, y := range j.Years {
		frame := j.outputFrame(j.renderFrame(y), y)
		out.Image = append(out.Image, indexer.toPaletted(frame))
		if i == total-1 {
			out.Delay = append(out.Delay, 300) // hold the final picture for 3 seconds
		} else {
			out.Delay = append(out.Delay, delay)
		}
		if progress != nil && !progress(i+1, total) {
			return nil, errGIFCancelled
		}
	}
	return out, nil
}

// fetchBase downloads the map tiles covering the frame and composes them.
func (j *gifJob) fetchBase(mv *MapView, centerLat, centerLon float64, cancelled func() bool) error {
	const tileSize = 256
	tiles := GetVisibleTiles(centerLat, centerLon, j.Zoom, j.W+tileSize, j.H+tileSize)
	if len(tiles) == 0 {
		return errors.New("no map tiles for this view")
	}
	j.MinX, _, j.MinY, _ = calculateTileBounds(tiles)

	centerTile := LatLngToTile(centerLat, centerLon, j.Zoom)
	centerOff := latLngToTilePixelOffset(centerLat, centerLon, j.Zoom)
	j.GridX = float64(j.W)/2 - (float64((centerTile.X-j.MinX)*tileSize) + float64(centerOff.X))
	j.GridY = float64(j.H)/2 - (float64((centerTile.Y-j.MinY)*tileSize) + float64(centerOff.Y))

	j.Base = image.NewRGBA(image.Rect(0, 0, j.W, j.H))
	draw.Draw(j.Base, j.Base.Bounds(), &image.Uniform{color.RGBA{R: 200, G: 220, B: 240, A: 255}}, image.Point{}, draw.Src)

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	var failed int32
	for _, t := range tiles {
		wg.Add(1)
		go func(t MapTile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if cancelled() {
				return
			}
			img, err := mv.downloadRawTile(t.X, t.Y, t.Zoom)
			if err != nil || img == nil {
				atomic.AddInt32(&failed, 1)
				return
			}
			px := int(j.GridX) + (t.X-j.MinX)*tileSize
			py := int(j.GridY) + (t.Y-j.MinY)*tileSize
			mu.Lock()
			draw.Draw(j.Base, image.Rect(px, py, px+tileSize, py+tileSize), img, image.Point{}, draw.Over)
			mu.Unlock()
		}(t)
	}
	wg.Wait()
	if cancelled() {
		return errGIFCancelled
	}
	if int(failed) == len(tiles) {
		return errors.New("map tiles could not be downloaded - check your internet connection")
	}
	return nil
}

// showGIFExport asks where to save, then renders the timeline animation as an
// animated GIF in the background with a progress dialog.
func (mv *MapView) exportMapAsGIF() {
	if mv.markers == nil {
		mv.loadMarkers()
	}
	if mv.timelineMaxYear <= mv.timelineMinYear {
		dialog.ShowInformation("Nothing to Animate",
			"There are no dated events in the current view, so there is no timeline to animate.", mv.window)
		return
	}

	vw, vh := mv.viewportSize()
	job := &gifJob{
		W: vw, H: vh,
		Zoom:      mv.zoomLevel,
		Markers:   mv.filterMarkersAt(false),
		ShowHeat:  mv.showHeat,
		ShowPaths: mv.showPaths,
		Branches:  mv.branches,
		Years:     gifYears(mv.timelineMinYear, mv.timelineMaxYear, gifMaxFrames),
	}
	// Render everything that is visible, then scale down to fit the size caps,
	// so the GIF shows the same area as the window rather than a cropped part.
	job.OutW, job.OutH = vw, vh
	if scale := minFloat(1, minFloat(float64(gifMaxWidth)/float64(vw), float64(gifMaxHeight)/float64(vh))); scale < 1 {
		job.OutW, job.OutH = maxInt(1, round(float64(vw)*scale)), maxInt(1, round(float64(vh)*scale))
	}
	centerLat, centerLon := mv.centerLat, mv.centerLon

	saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		mv.runGIFExport(job, centerLat, centerLon, writer)
	}, mv.window)
	saveDialog.SetFileName("map_timeline.gif")
	saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{".gif"}))
	saveDialog.Show()
}

// runGIFExport renders and writes the GIF in the background, reporting
// progress in a dialog that also offers Cancel.
func (mv *MapView) runGIFExport(job *gifJob, centerLat, centerLon float64, writer io.WriteCloser) {
	var cancelled, finished atomic.Bool
	bar := widget.NewProgressBar()
	status := widget.NewLabel("Downloading map tiles...")
	progress := dialog.NewCustom("Creating Animated GIF", "Cancel",
		container.NewVBox(status, bar), mv.window)
	progress.SetOnClosed(func() {
		if !finished.Load() {
			cancelled.Store(true)
		}
	})
	progress.Resize(fyne.NewSize(420, 140))
	progress.Show()

	go func() {
		defer writer.Close()

		finish := func(err error) {
			fyne.Do(func() {
				finished.Store(true)
				progress.Hide()
				switch {
				case err == nil:
					dialog.ShowInformation("GIF Saved",
						fmt.Sprintf("Saved a %d-frame animation (%d x %d).", len(job.Years), job.outW(), job.outH()), mv.window)
				case errors.Is(err, errGIFCancelled):
					// user chose to stop: nothing to report
				default:
					dialog.ShowError(fmt.Errorf("could not create the GIF: %w", err), mv.window)
				}
			})
		}

		if err := job.fetchBase(mv, centerLat, centerLon, cancelled.Load); err != nil {
			finish(err)
			return
		}
		fyne.Do(func() { status.SetText("Rendering frames...") })

		g, err := job.encode(func(done, total int) bool {
			fyne.Do(func() { bar.SetValue(float64(done) / float64(total)) })
			return !cancelled.Load()
		})
		if err != nil {
			finish(err)
			return
		}
		fyne.Do(func() { status.SetText("Saving...") })
		finish(gif.EncodeAll(writer, g))
	}()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (j *gifJob) outW() int {
	if j.OutW > 0 {
		return j.OutW
	}
	return j.W
}

func (j *gifJob) outH() int {
	if j.OutH > 0 {
		return j.OutH
	}
	return j.H
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
