package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"genealogy/internal/videothumb"
	"genealogy/store"
)

// thumbnailForNonImage returns the thumbnail for a document or video. Videos get a
// real frame when they are in a format videothumb can read; everything else (and any
// video that cannot be read) gets the colour-coded placeholder.
func thumbnailForNonImage(mediaType string, data []byte) []byte {
	if mediaType == "video" {
		if thumb, err := videothumb.Thumbnail(bytes.NewReader(data), thumbnailSize); err == nil {
			return thumb
		}
	}
	return createPlaceholderThumbnail(mediaType)
}

// videoThumbnailFromFile makes a thumbnail from a video file on disk, reading only
// the part of the file it needs. real is false when the placeholder was used
// because the video's format cannot be previewed.
func videoThumbnailFromFile(path string) (thumb []byte, real bool) {
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		if t, err := videothumb.Thumbnail(f, thumbnailSize); err == nil {
			return t, true
		}
	}
	return createPlaceholderThumbnail("video"), false
}

// videoThumbnailResult summarises refreshVideoThumbnails.
type videoThumbnailResult struct {
	Updated     int      // got a real thumbnail
	AlreadyDone int      // already had one
	Unsupported int      // a video format that cannot be previewed (for example HEVC)
	Failed      []string // missing files and other problems
}

// refreshVideoThumbnails gives every video that still has the placeholder a real
// thumbnail, where its format allows. Videos that already have one are left alone,
// so it is safe to run again.
func refreshVideoThumbnails(s *store.Store, report func(done, total int, title string)) (videoThumbnailResult, error) {
	var res videoThumbnailResult
	all, err := s.GetAllMedia()
	if err != nil {
		return res, err
	}
	var videos []store.Media
	for _, m := range all {
		if m.MediaType == "video" {
			videos = append(videos, m)
		}
	}
	placeholder := createPlaceholderThumbnail("video")
	for i, m := range videos {
		if report != nil {
			report(i, len(videos), m.Title)
		}
		if current, err := s.GetMediaThumbnail(m.ID); err == nil && len(current) > 0 && !bytes.Equal(current, placeholder) {
			res.AlreadyDone++
			continue
		}
		var source io.ReadSeeker
		var opened io.Closer // a linked file, closed as soon as we are done with it
		if m.IsExternal {
			f, err := os.Open(m.ExternalPath)
			if err != nil {
				res.Failed = append(res.Failed, fmt.Sprintf("%s: the linked file could not be read", m.Title))
				continue
			}
			source, opened = f, f
		} else {
			full, err := s.GetMediaByID(m.ID)
			if err != nil || len(full.FullImage) == 0 {
				res.Failed = append(res.Failed, fmt.Sprintf("%s: no stored video data", m.Title))
				continue
			}
			source = bytes.NewReader(full.FullImage)
		}
		thumb, err := videothumb.Thumbnail(source, thumbnailSize)
		if opened != nil {
			opened.Close()
		}
		switch {
		case errors.Is(err, videothumb.ErrUnsupported):
			res.Unsupported++
		case err != nil:
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", m.Title, err))
		default:
			if err := s.SetMediaThumbnail(m.ID, thumb); err != nil {
				res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", m.Title, err))
				continue
			}
			res.Updated++
		}
	}
	if report != nil {
		report(len(videos), len(videos), "Done")
	}
	return res, nil
}

// confirmVideoThumbnails offers to make real thumbnails for existing videos.
func confirmVideoThumbnails(w fyne.Window, s *store.Store, onDone func()) {
	videoCount := 0
	if all, err := s.GetAllMedia(); err == nil {
		for _, m := range all {
			if m.MediaType == "video" {
				videoCount++
			}
		}
	}
	if videoCount == 0 {
		dialog.ShowInformation("Make Video Thumbnails", "There are no videos in this database.", w)
		return
	}
	dialog.ShowConfirm("Make Video Thumbnails",
		"This takes a picture from each video that still shows a plain coloured placeholder, so you can recognise it. "+
			"Your videos are not changed.\n\nContinue?",
		func(ok bool) {
			if !ok {
				return
			}
			var res videoThumbnailResult
			var runErr error
			runWithProgressBar(w, "Making Video Thumbnails", videoCount, func(report func(int, string)) error {
				res, runErr = refreshVideoThumbnails(s, func(done, total int, title string) {
					shown := done + 1
					if shown > total {
						shown = total
					}
					report(done, fmt.Sprintf("%d of %d: %s", shown, total, title))
				})
				return runErr
			}, func(err error) {
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				dialog.ShowInformation("Video Thumbnails", describeVideoThumbnails(res), w)
				if onDone != nil {
					onDone()
				}
			})
		}, w)
}

func describeVideoThumbnails(r videoThumbnailResult) string {
	lines := []string{fmt.Sprintf("%d video thumbnail(s) made.", r.Updated)}
	if r.AlreadyDone > 0 {
		lines = append(lines, fmt.Sprintf("%d already had one.", r.AlreadyDone))
	}
	if r.Unsupported > 0 {
		lines = append(lines, fmt.Sprintf("\n%d video(s) use a format that cannot be previewed here (for example HEVC/H.265 from an iPhone set to 'High Efficiency'), so they keep the placeholder. "+
			"They still play normally.", r.Unsupported))
	}
	if len(r.Failed) > 0 {
		lines = append(lines, fmt.Sprintf("\n%d problem(s):", len(r.Failed)))
		for i, f := range r.Failed {
			if i == 8 {
				lines = append(lines, "  ...")
				break
			}
			lines = append(lines, "  "+f)
		}
	}
	return strings.Join(lines, "\n")
}
