package ui

import (
	"fmt"
	"os"
	"path/filepath"
)

// Stored photos, PDFs and videos are opened in the system's own viewer, which needs
// a real file. Those temporary copies are plain (decrypted) data, so they live in one
// private folder that is emptied when the app starts and when it quits, instead of
// being left in the system temp folder indefinitely.

func mediaTempDir() string {
	return filepath.Join(os.TempDir(), "KrankyBearGenealogy-media")
}

// writeMediaTempFile saves data to a new owner-only temporary file ending in ext
// and returns its path.
func writeMediaTempFile(ext string, data []byte) (string, error) {
	dir := mediaTempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("failed to create temporary folder: %w", err)
	}
	f, err := os.CreateTemp(dir, "media-*"+ext)
	if err != nil {
		return "", fmt.Errorf("failed to create temporary file: %w", err)
	}
	path := f.Name()
	_ = f.Chmod(0o600)
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("failed to write temporary file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("failed to write temporary file: %w", err)
	}
	return path, nil
}

// cleanupMediaTemp removes every temporary media copy. Best effort: a file a viewer
// still has open may not be removable (Windows), and that is fine.
func cleanupMediaTemp() {
	os.RemoveAll(mediaTempDir())
}

// windowTitleFor is the main window's title, with a lock for protected databases.
func windowTitleFor(dbPath string, protected bool) string {
	title := fmt.Sprintf("KrankyBear Genealogy - %s", filepath.Base(dbPath))
	if protected {
		title += " 🔒"
	}
	return title
}
