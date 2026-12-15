package importer

import (
	"bytes"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

// thumbnailSize matches the size the media screens use for thumbnails.
const thumbnailSize = 150

// mimeExtensions maps stored MIME types to the file extension to write.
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

// mimeForExt returns the MIME type for a file extension (with dot).
func mimeForExt(ext string) string {
	ext = strings.ToLower(ext)
	for m, e := range mimeExtensions {
		if e == ext {
			return m
		}
	}
	if ext == ".jpeg" {
		return "image/jpeg"
	}
	if m := mime.TypeByExtension(ext); m != "" {
		return strings.SplitN(m, ";", 2)[0]
	}
	return "application/octet-stream"
}

// mediaTypeForExt classifies a file as the app's "image", "video" or "document".
func mediaTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return "image"
	case ".mp4", ".m4v", ".mov":
		return "video"
	}
	return "document"
}

// gedcomMediaType is the GEDCOM 5.5.1 media type word for an app media type.
func gedcomMediaType(mediaType string) string {
	switch mediaType {
	case "image":
		return "photo"
	case "video":
		return "video"
	case "audio":
		return "audio"
	}
	return "electronic"
}

// safeFileName makes text usable as a file name on every platform.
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

// makeThumbnail returns a JPEG thumbnail of an image file's bytes, or nil when
// the bytes are not an image the app can decode.
func makeThumbnail(data []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	thumb := imaging.Fit(img, thumbnailSize, thumbnailSize, imaging.Lanczos)
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 85}); err != nil {
		return nil
	}
	return buf.Bytes()
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// locateMediaFile finds the file a GEDCOM FILE value points at. The path is tried
// as written, then relative to the GEDCOM file's folder, then with leading folders
// dropped one at a time, so a Windows path from another computer, or a folder that
// was zipped and moved, still resolves. It returns "" when nothing matches.
func locateMediaFile(baseDir, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "://") {
		return "" // empty, or a web address: nothing to read from disk
	}
	norm := strings.ReplaceAll(ref, `\`, "/")

	// As written (an absolute path on this computer, or relative to the working folder)
	if isRegularFile(filepath.FromSlash(norm)) {
		return filepath.FromSlash(norm)
	}

	// Drop a Windows drive letter, then try shorter and shorter tails under the GEDCOM folder.
	if len(norm) >= 2 && norm[1] == ':' {
		norm = norm[2:]
	}
	var parts []string
	for _, p := range strings.Split(norm, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	if baseDir == "" {
		return ""
	}
	for i := 0; i < len(parts); i++ {
		if parts[i] == ".." {
			continue
		}
		cand := filepath.Join(baseDir, filepath.Join(parts[i:]...))
		if isRegularFile(cand) {
			return cand
		}
	}
	return ""
}
