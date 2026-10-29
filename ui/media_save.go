package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

// mimeExtensions maps stored MIME types back to file extensions (the reverse of getMimeType).
var mimeExtensions = map[string]string{
	"image/jpeg":         ".jpg",
	"image/png":          ".png",
	"image/gif":          ".gif",
	"image/webp":         ".webp",
	"application/pdf":    ".pdf",
	"video/mp4":          ".mp4",
	"video/x-m4v":        ".m4v",
	"video/quicktime":    ".mov",
	"application/msword": ".doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
	"application/vnd.ms-excel": ".xls",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.ms-powerpoint":                                             ".ppt",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
}

// isVideoExt reports whether a file extension (with dot, any case) is a video type
// the app accepts: MP4, M4V (Apple/VLC/iTunes) and QuickTime MOV.
func isVideoExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".m4v", ".mov":
		return true
	}
	return false
}

// mediaFileExtension returns the file extension (with dot) a saved copy of m should have.
func mediaFileExtension(m *store.Media) string {
	if ext, ok := mimeExtensions[strings.ToLower(m.MimeType)]; ok {
		return ext
	}
	if ext := filepath.Ext(m.ExternalPath); ext != "" {
		return strings.ToLower(ext)
	}
	return strings.ToLower(filepath.Ext(m.Title))
}

// safeFileName makes a title usable as a file name on every platform.
func safeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if name == "" {
		return "media"
	}
	return name
}

// suggestedMediaFileName is the default name offered when saving m to disk.
func suggestedMediaFileName(m *store.Media) string {
	name := safeFileName(m.Title)
	ext := mediaFileExtension(m)
	if ext != "" && !strings.HasSuffix(strings.ToLower(name), ext) {
		name += ext
	}
	return name
}

// mediaFileBytes returns the file content of m: the stored data for database
// media, or the linked file's current content for external media.
func mediaFileBytes(m *store.Media) ([]byte, error) {
	if m.IsExternal {
		data, err := os.ReadFile(m.ExternalPath)
		if err != nil {
			return nil, fmt.Errorf("the linked file could not be read: %s", m.ExternalPath)
		}
		return data, nil
	}
	if len(m.FullImage) == 0 {
		return nil, fmt.Errorf("no file data is stored for this item")
	}
	return m.FullImage, nil
}

// exifInfoText returns " | EXIF date: YYYY-MM-DD" for a JPEG that has a date taken
// in its EXIF data, or "" otherwise. It lets the viewers show what is actually
// stored in the photo itself, which can differ from the record's Date Taken.
func exifInfoText(m *store.Media) string {
	if !isJPEGMedia(m) {
		return ""
	}
	var date string
	var ok bool
	if m.IsExternal {
		date, ok = exifdate.FromFile(m.ExternalPath)
	} else {
		date, ok = exifdate.DateTaken(m.FullImage)
	}
	if !ok {
		return ""
	}
	return " | EXIF date: " + date
}

// describeSavedMedia is the confirmation shown after saving, including (for JPEGs)
// the EXIF date read back from the bytes that were written.
func describeSavedMedia(m *store.Media, data []byte, path string) string {
	msg := fmt.Sprintf("Saved %.1f KB to:\n%s", float64(len(data))/1024.0, path)
	if strings.HasSuffix(strings.ToLower(path), ".jpg") || strings.HasSuffix(strings.ToLower(path), ".jpeg") {
		if date, ok := exifdate.DateTaken(data); ok {
			msg += "\n\nEXIF date taken in this file: " + date
		} else {
			msg += "\n\nThis photo has no EXIF date taken."
		}
	}
	return msg
}

// saveMediaToFile asks where to save media mediaID and writes it there. The
// content is read before the dialog opens, so choosing the original file of a
// linked photo as the destination cannot lose data.
func saveMediaToFile(w fyne.Window, s *store.Store, mediaID int64) {
	m, err := s.GetMediaByID(mediaID)
	if err != nil {
		dialog.ShowError(fmt.Errorf("Failed to load media: %w", err), w)
		return
	}
	data, err := mediaFileBytes(m)
	if err != nil {
		dialog.ShowError(fmt.Errorf("Cannot save: %w", err), w)
		return
	}

	fd := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if uc == nil {
			return
		}
		defer uc.Close()
		if _, err := uc.Write(data); err != nil {
			dialog.ShowError(fmt.Errorf("Failed to write file: %w", err), w)
			return
		}
		dialog.ShowInformation("Saved", describeSavedMedia(m, data, uc.URI().Path()), w)
	}, w)
	fd.SetFileName(suggestedMediaFileName(m))
	fd.Show()
}

// newSaveMediaButton returns a "Save to File..." button for media mediaID.
func newSaveMediaButton(w fyne.Window, s *store.Store, mediaID int64) *widget.Button {
	return widget.NewButton("Save to File...", func() { saveMediaToFile(w, s, mediaID) })
}
