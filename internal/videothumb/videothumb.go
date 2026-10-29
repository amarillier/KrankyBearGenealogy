// Package videothumb makes a thumbnail from a video's own frames, in pure Go (no
// ffmpeg, no cgo, so the app stays a single binary). It supports H.264 video in a
// progressive MP4 or MOV file, which covers what iPhones record in "Most
// Compatible" mode and most cameras and phones. Other video (HEVC/H.265, fragmented
// MP4, other containers) returns ErrUnsupported and the caller falls back to a
// placeholder.
//
// Only one frame is ever decoded: a keyframe about a second in. The file is not
// read beyond its index and that one frame, so large videos are cheap.
package videothumb

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"

	"github.com/Eyevinn/hi264/pkg/decoder"
	"github.com/Eyevinn/hi264/pkg/frame"
	"github.com/Eyevinn/hi264/pkg/yuv"
	"github.com/Eyevinn/mp4ff/avc"
	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/disintegration/imaging"
)

// ErrUnsupported means the file is a kind of video this package cannot thumbnail.
var ErrUnsupported = errors.New("unsupported video: thumbnails need H.264 in a progressive MP4 or MOV file")

const (
	maxCodedDimension = 8192     // refuse absurd frame sizes
	maxSampleBytes    = 64 << 20 // a single keyframe is never this large
	maxCandidates     = 20       // how many keyframes to consider
)

// Thumbnail returns a JPEG of a frame from the video in rs, fitted inside a
// maxDim x maxDim box and turned the right way up.
func Thumbnail(rs io.ReadSeeker, maxDim int) ([]byte, error) {
	img, err := Frame(rs, maxDim)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Frame decodes a representative keyframe, applies the video's rotation, and
// returns it no larger than maxDim on its longest side.
func Frame(rs io.ReadSeeker, maxDim int) (img image.Image, err error) {
	if maxDim < 1 {
		return nil, fmt.Errorf("maxDim must be positive")
	}
	// The decoder works on untrusted files: a malformed one must produce an error, not a crash
	defer func() {
		if r := recover(); r != nil {
			img, err = nil, fmt.Errorf("could not decode video frame: %v", r)
		}
	}()

	mf, err := mp4.DecodeFile(rs, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
	if err != nil || mf.Moov == nil {
		return nil, ErrUnsupported
	}
	if mf.IsFragmented() {
		return nil, ErrUnsupported
	}
	trak := firstH264Track(mf.Moov)
	if trak == nil {
		return nil, ErrUnsupported
	}
	stbl := trak.Mdia.Minf.Stbl
	avcx := stbl.Stsd.AvcX
	if avcx.Width > maxCodedDimension || avcx.Height > maxCodedDimension {
		return nil, fmt.Errorf("video frame too large (%dx%d)", avcx.Width, avcx.Height)
	}

	candidates := keyframeCandidates(trak)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("video has no frames")
	}
	pick := chooseKeyframe(trak, candidates)

	fr, err := decodeSample(mf, trak, rs, pick)
	if err != nil && pick != candidates[0] {
		fr, err = decodeSample(mf, trak, rs, candidates[0]) // the first one is nearly always a plain IDR
	}
	if err != nil {
		return nil, err
	}
	return finish(fr, trak.Tkhd.Matrix, maxDim), nil
}

// firstH264Track returns the first video track whose samples are H.264.
func firstH264Track(moov *mp4.MoovBox) *mp4.TrakBox {
	for _, t := range moov.Traks {
		if t.Mdia == nil || t.Mdia.Hdlr == nil || t.Mdia.Hdlr.HandlerType != "vide" ||
			t.Mdia.Minf == nil || t.Mdia.Minf.Stbl == nil || t.Mdia.Minf.Stbl.Stsd == nil ||
			t.Mdia.Minf.Stbl.Stsz == nil || t.Mdia.Minf.Stbl.Stsc == nil || t.Tkhd == nil || t.Mdia.Mdhd == nil {
			continue
		}
		if x := t.Mdia.Minf.Stbl.Stsd.AvcX; x != nil && x.AvcC != nil && len(x.AvcC.SPSnalus) > 0 && len(x.AvcC.PPSnalus) > 0 {
			return t
		}
	}
	return nil
}

// keyframeCandidates lists sample numbers (one-based) that can be decoded on their
// own. A file with no sync-sample table has only keyframes.
func keyframeCandidates(trak *mp4.TrakBox) []uint32 {
	n := trak.GetNrSamples()
	if n == 0 {
		return nil
	}
	if stss := trak.Mdia.Minf.Stbl.Stss; stss != nil && len(stss.SampleNumber) > 0 {
		list := stss.SampleNumber
		if len(list) > maxCandidates {
			list = list[:maxCandidates]
		}
		out := make([]uint32, 0, len(list))
		for _, s := range list {
			if s >= 1 && s <= n {
				out = append(out, s)
			}
		}
		return out
	}
	out := make([]uint32, 0, maxCandidates*30)
	for s := uint32(1); s <= n && s <= maxCandidates*30; s++ {
		out = append(out, s)
	}
	return out
}

// chooseKeyframe picks the first keyframe at least one second in (the very first
// frame is often a fade-in or a blur), or the first one for a shorter clip.
func chooseKeyframe(trak *mp4.TrakBox, candidates []uint32) uint32 {
	stts := trak.Mdia.Minf.Stbl.Stts
	timescale := uint64(trak.Mdia.Mdhd.Timescale)
	if stts == nil || timescale == 0 {
		return candidates[0]
	}
	for _, s := range candidates {
		if t, _, err := stts.GetDecodeTime(s); err == nil && t >= timescale {
			return s
		}
	}
	return candidates[0]
}

// decodeSample reads one sample and decodes it, supplying the stream's parameter
// sets (which MP4 keeps in the track header, not in the samples).
func decodeSample(mf *mp4.File, trak *mp4.TrakBox, rs io.ReadSeeker, sampleNr uint32) (*frame.Frame, error) {
	stsz := trak.Mdia.Minf.Stbl.Stsz
	if size := sampleSize(stsz, sampleNr); size == 0 || size > maxSampleBytes {
		return nil, fmt.Errorf("video frame has an unusable size (%d bytes)", size)
	}
	data, err := mf.ReadSampleData(trak, sampleNr, sampleNr, rs, nil)
	if err != nil {
		return nil, fmt.Errorf("read video frame: %w", err)
	}
	nalus, err := avc.GetNalusFromSample(data)
	if err != nil {
		return nil, fmt.Errorf("read video frame: %w", err)
	}
	avcC := trak.Mdia.Minf.Stbl.Stsd.AvcX.AvcC
	all := make([][]byte, 0, len(avcC.SPSnalus)+len(avcC.PPSnalus)+len(nalus))
	all = append(append(append(all, avcC.SPSnalus...), avcC.PPSnalus...), nalus...)
	fr, err := decoder.New().DecodeNALUs(all)
	if err != nil {
		return nil, fmt.Errorf("decode video frame: %w", err)
	}
	if fr == nil || fr.Width < 1 || fr.Height < 1 || fr.Width > maxCodedDimension || fr.Height > maxCodedDimension ||
		len(fr.Y) < fr.StrideY*fr.Height || fr.StrideY < fr.Width {
		return nil, fmt.Errorf("decode video frame: unusable result")
	}
	return fr, nil
}

// sampleSize returns the byte size of a one-based sample, or 0 if unknown.
func sampleSize(stsz *mp4.StszBox, sampleNr uint32) uint32 {
	if stsz.SampleUniformSize != 0 {
		return stsz.SampleUniformSize
	}
	if sampleNr == 0 || int(sampleNr) > len(stsz.SampleSize) {
		return 0
	}
	return stsz.SampleSize[sampleNr-1]
}

// finish converts a decoded frame to RGB using the stream's own colour space,
// shrinks it, and turns it upright according to the track's display matrix.
func finish(fr *frame.Frame, matrix [9]int32, maxDim int) image.Image {
	cs := yuv.BT709
	if fr.ColorDescriptionValid {
		cs = yuv.ColorSpaceFromMatrixCoefficients(fr.MatrixCoefficients)
	} else if fr.Height < 720 {
		cs = yuv.BT601
	}
	rng := yuv.LimitedRange
	if fr.VideoFullRangeFlag {
		rng = yuv.FullRange
	}

	// Sample every step-th pixel so a 4K frame is not fully converted just to be shrunk
	step := max(fr.Width, fr.Height) / (maxDim * 2)
	if step < 1 {
		step = 1
	}
	w, h := (fr.Width+step-1)/step, (fr.Height+step-1)/step
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for oy := 0; oy < h; oy++ {
		y := min(oy*step+step/2, fr.Height-1)
		for ox := 0; ox < w; ox++ {
			x := min(ox*step+step/2, fr.Width-1)
			ci := (y/2)*fr.StrideC + x/2
			r, g, b := yuv.YCbCrToRGBCS(int(fr.Y[y*fr.StrideY+x]), int(fr.Cb[ci]), int(fr.Cr[ci]), cs, rng)
			img.SetRGBA(ox, oy, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}

	var out image.Image = orientationOf(matrix).apply(img)
	if b := out.Bounds(); b.Dx() > maxDim || b.Dy() > maxDim {
		out = imaging.Fit(out, maxDim, maxDim, imaging.Lanczos)
	}
	return out
}

// orientation is how a video must be turned and/or flipped to be shown the right
// way up: the 2x2 part {a, b / c, d} of its display matrix, with every entry
// -1, 0 or 1. Phones write a plain rotation (an iPhone portrait clip is 90 degrees
// clockwise); other software, such as VLC, can write a flip or a transpose.
type orientation struct{ a, b, c, d int }

var identity = orientation{1, 0, 0, 1}

// orientationOf reads the orientation from a track display matrix
// {a, b, u, c, d, v, x, y, w} (16.16 fixed point). A matrix that is not a plain
// rotation or flip (scaling, shearing) is treated as no change.
func orientationOf(m [9]int32) orientation {
	unit := func(v int32) (int, bool) {
		const one, tolerance = 65536, 2048
		switch {
		case v > -tolerance && v < tolerance:
			return 0, true
		case v > one-tolerance && v < one+tolerance:
			return 1, true
		case v < -one+tolerance && v > -one-tolerance:
			return -1, true
		}
		return 0, false
	}
	a, okA := unit(m[0])
	b, okB := unit(m[1])
	c, okC := unit(m[3])
	d, okD := unit(m[4])
	if !(okA && okB && okC && okD) {
		return identity
	}
	// it must be a signed permutation: exactly one non-zero per row and column
	if a*a+b*b != 1 || c*c+d*d != 1 || a*a+c*c != 1 || b*b+d*d != 1 {
		return identity
	}
	return orientation{a, b, c, d}
}

// swapsAxes reports whether width and height trade places (a quarter turn or a transpose).
func (o orientation) swapsAxes() bool { return o.a == 0 }

// apply returns img shown according to o. With the display matrix as
// x' = a*x + c*y, y' = b*x + d*y, each output pixel (ox, oy) comes from the source
// pixel (a*ox + b*oy, c*ox + d*oy), shifted back into range when an axis is reversed.
func (o orientation) apply(img *image.RGBA) *image.RGBA {
	if o == identity {
		return img
	}
	sw, sh := img.Bounds().Dx(), img.Bounds().Dy()
	ow, oh := sw, sh
	if o.swapsAxes() {
		ow, oh = sh, sw
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for oy := 0; oy < oh; oy++ {
		for ox := 0; ox < ow; ox++ {
			sx := o.a*ox + o.b*oy
			sy := o.c*ox + o.d*oy
			if o.a+o.b < 0 {
				sx += sw - 1
			}
			if o.c+o.d < 0 {
				sy += sh - 1
			}
			out.SetRGBA(ox, oy, img.RGBAAt(sx, sy))
		}
	}
	return out
}
