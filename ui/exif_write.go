package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

// fullISODate returns s as "YYYY-MM-DD" if it is a complete, real date. EXIF can
// only hold full dates, so partial ones ("1925", "abt 1950") are not accepted.
func fullISODate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 10 {
		return "", false
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return "", false
	}
	return s, true
}

// isJPEGMedia reports whether media is a JPEG photo, the only type whose EXIF can be written.
func isJPEGMedia(m *store.Media) bool {
	if m.MediaType != "image" {
		return false
	}
	if strings.Contains(strings.ToLower(m.MimeType), "jpeg") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(m.ExternalPath))
	return ext == ".jpg" || ext == ".jpeg"
}

// exifWriteMessage turns an exifdate error into something a person can act on.
func exifWriteMessage(err error) string {
	if errors.Is(err, exifdate.ErrNoDateTag) {
		return "the photo already has EXIF data without a date-taken field, and adding one could damage it"
	}
	return err.Error()
}

// writeDateIntoStoredPhoto sets the EXIF date inside a photo stored in the
// database. It only changes m in memory; the caller saves it.
func writeDateIntoStoredPhoto(m *store.Media, isoDate string) error {
	if m.IsExternal {
		return fmt.Errorf("the photo is linked to a file, not stored in the database")
	}
	if len(m.FullImage) == 0 {
		return fmt.Errorf("the photo has no stored image data")
	}
	out, err := exifdate.SetDate(m.FullImage, isoDate)
	if err != nil {
		return err
	}
	m.FullImage = out
	m.FileSize = int64(len(out))
	return nil
}

// datedCopyPath suggests where to save a dated copy of src: the same folder,
// "<name>-dated.<ext>", with -2, -3... added if that name is taken. It never
// returns a path that already exists.
func datedCopyPath(src string) string {
	dir, base := filepath.Split(src)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	candidate := filepath.Join(dir, name+"-dated"+ext)
	for n := 2; ; n++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s-dated-%d%s", name, n, ext))
	}
}

// writeDatedCopy writes a copy of the JPEG at src to dst with its EXIF date set.
// It never modifies src and refuses to overwrite an existing file.
func writeDatedCopy(src, dst, isoDate string) error {
	if a, err := filepath.Abs(src); err == nil {
		if b, err := filepath.Abs(dst); err == nil && a == b {
			return fmt.Errorf("refusing to overwrite the original file")
		}
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	out, err := exifdate.SetDate(data, isoDate)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(out); err != nil {
		f.Close()
		os.Remove(dst)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

// offerDatedCopy asks to save a copy of a linked photo with isoDate in its EXIF
// data, leaving the original untouched, then offers to link the record to the
// copy. done is called when the whole exchange is finished.
func offerDatedCopy(w fyne.Window, s *store.Store, m *store.Media, isoDate string, done func()) {
	finish := func() {
		if done != nil {
			done()
		}
	}
	if _, err := os.Stat(m.ExternalPath); err != nil {
		dialog.ShowError(fmt.Errorf("The date was saved, but the original photo could not be found to copy:\n%s", m.ExternalPath), w)
		finish()
		return
	}
	dst := datedCopyPath(m.ExternalPath)
	dialog.ShowConfirm("Save Dated Copy?",
		fmt.Sprintf("The date was saved. To put %s into the photo's EXIF data, a NEW COPY of the file will be made. "+
			"Your original is not changed.\n\nOriginal:\n%s\n\nNew copy:\n%s", isoDate, m.ExternalPath, dst),
		func(ok bool) {
			if !ok {
				finish()
				return
			}
			if err := writeDatedCopy(m.ExternalPath, dst, isoDate); err != nil {
				dialog.ShowError(fmt.Errorf("Could not save the copy: %s", exifWriteMessage(err)), w)
				finish()
				return
			}
			dialog.ShowConfirm("Copy Saved",
				fmt.Sprintf("A new copy with the date in its EXIF data was saved:\n%s\n\nThe original was not changed.\n\n"+
					"Link this photo record to the new copy instead of the original?", dst),
				func(link bool) {
					if link {
						m.ExternalPath = dst
						if info, err := os.Stat(dst); err == nil {
							m.FileSize = info.Size()
						}
						if err := s.UpdateMedia(m); err != nil {
							dialog.ShowError(err, w)
						}
					}
					finish()
				}, w)
		}, w)
}
