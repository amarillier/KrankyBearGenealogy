package importer

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// A GEDCOM zip, as written by the exporter, holds one .ged file and its media
// folder. Reading one unpacks it into a temporary folder so the photos are found
// beside the GEDCOM file exactly as they would be after unzipping by hand. The
// folder is removed by ParsedGedcom.Cleanup once the photos have been read.

const maxZipUnpacked = 8 << 30 // refuse archives that would unpack to more than this

// IsGedcomZip reports whether a path looks like a GEDCOM zip.
func IsGedcomZip(p string) bool { return strings.EqualFold(filepath.Ext(p), ".zip") }

// extractGedcomZip unpacks a zip into a new temporary folder and returns the path
// of the GEDCOM file inside it, with a function that removes the folder.
func extractGedcomZip(zipPath string) (gedPath string, cleanup func(), err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", nil, fmt.Errorf("could not open the zip file: %w", err)
	}
	defer zr.Close()

	var total uint64
	for _, f := range zr.File {
		total += f.UncompressedSize64
	}
	if total > maxZipUnpacked {
		return "", nil, errors.New("the zip file is too large to unpack")
	}

	dir, err := os.MkdirTemp("", "krankybear-gedcom-*")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.RemoveAll(dir) }
	fail := func(err error) (string, func(), error) {
		cleanup()
		return "", nil, err
	}

	var geds []string // names of the .ged entries
	for _, f := range zr.File {
		name := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(path.Base(name), "._") {
			continue
		}
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, ":") {
			return fail(fmt.Errorf("the zip file contains an unsafe path: %q", f.Name))
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fail(err)
		}
		if err := copyZipEntry(f, dst); err != nil {
			return fail(err)
		}
		if strings.EqualFold(path.Ext(name), ".ged") {
			geds = append(geds, name)
		}
	}

	chosen, err := chooseGed(geds)
	if err != nil {
		return fail(err)
	}
	return filepath.Join(dir, filepath.FromSlash(chosen)), cleanup, nil
}

func copyZipEntry(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	// Never write more than the archive declared, so a lying entry cannot fill the disk.
	if _, err := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// chooseGed picks the GEDCOM file to import: the only one, or else the one nearest
// the top of the archive when that is unambiguous.
func chooseGed(names []string) (string, error) {
	if len(names) == 0 {
		return "", errors.New("there is no GEDCOM (.ged) file in the zip")
	}
	best, tie := names[0], false
	depth := func(n string) int { return strings.Count(n, "/") }
	for _, n := range names[1:] {
		switch d := depth(n); {
		case d < depth(best):
			best, tie = n, false
		case d == depth(best):
			tie = true
		}
	}
	if tie {
		return "", fmt.Errorf("the zip holds %d GEDCOM files; unzip it and import the one you want", len(names))
	}
	return best, nil
}
