package ui

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// The on-disk map tile cache.
//
// Every map tile is saved under the user's cache folder the first time it is
// shown, so reopening the map, maximising the window, exporting a PNG, PDF or GIF
// and working offline all reuse tiles instead of downloading them again. It also
// keeps to the OpenStreetMap tile usage policy: tiles are cached for at least a
// week, stale ones are re-checked with a conditional request, and a descriptive
// User-Agent is sent.

const (
	tileMaxAge     = 7 * 24 * time.Hour // tiles younger than this are used without asking the server
	tileMaxBytes   = 500 << 20          // total size the cache is trimmed to stay under
	tilePruneEvery = 400                // trim after this many new tiles are saved
	tileUserAgent  = "KrankyBearGenealogy (Genealogy Research Tool)"
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// tileStore fetches map tiles through a disk cache.
type tileStore struct {
	dir      string
	client   *http.Client
	urlFor   func(x, y, zoom int) string
	maxAge   time.Duration
	maxBytes int64

	saves   atomic.Int64
	pruning atomic.Bool
	now     func() time.Time
}

var (
	sharedTiles     *tileStore
	sharedTilesOnce sync.Once
)

// sharedTileStore returns the one tile store used by the whole app.
func sharedTileStore() *tileStore {
	sharedTilesOnce.Do(func() {
		sharedTiles = newTileStore(tileCacheDir())
		go sharedTiles.prune() // trim a cache that grew past its limit in an earlier session
	})
	return sharedTiles
}

// tileCacheDir is the folder tiles are saved in: the operating system's cache
// location, so it is never backed up and is safe to delete.
func tileCacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "KrankyBearGenealogy", "map-tiles")
}

func newTileStore(dir string) *tileStore {
	return &tileStore{
		dir:      dir,
		client:   &http.Client{Timeout: 10 * time.Second},
		urlFor:   GetTileURL,
		maxAge:   tileMaxAge,
		maxBytes: tileMaxBytes,
		now:      time.Now,
	}
}

func (ts *tileStore) path(x, y, zoom int) string {
	return filepath.Join(ts.dir, strconv.Itoa(zoom), strconv.Itoa(x), strconv.Itoa(y)+".png")
}

// Get returns the PNG data of a tile. A fresh saved copy is used as is. An old one
// is re-checked with the server (which usually answers "not modified"); if the
// server cannot be reached, the old copy is still returned so saved areas work
// offline. An error is returned only when there is neither a saved copy nor a
// network connection.
func (ts *tileStore) Get(x, y, zoom int) ([]byte, error) {
	path := ts.path(x, y, zoom)

	var saved []byte
	var savedAt time.Time
	if st, err := os.Stat(path); err == nil {
		if data, err := os.ReadFile(path); err == nil && bytes.HasPrefix(data, pngMagic) {
			saved, savedAt = data, st.ModTime()
		} else {
			os.Remove(path) // unreadable or damaged: fetch it again
		}
	}
	if saved != nil && ts.now().Sub(savedAt) < ts.maxAge {
		return saved, nil
	}

	data, notModified, err := ts.fetch(x, y, zoom, savedAt)
	switch {
	case err != nil && saved != nil:
		return saved, nil // offline or the server is busy: an old tile beats a gap
	case err != nil:
		return nil, err
	case notModified && saved == nil:
		return nil, fmt.Errorf("tile server sent no image")
	case notModified:
		ts.touch(path)
		return saved, nil
	}
	ts.save(path, data)
	return data, nil
}

// fetch downloads a tile. When have is set, the request asks the server to reply
// "not modified" if its copy is no newer, which avoids sending the image again.
func (ts *tileStore) fetch(x, y, zoom int, have time.Time) (data []byte, notModified bool, err error) {
	req, err := http.NewRequest("GET", ts.urlFor(x, y, zoom), nil)
	if err != nil {
		return nil, false, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", tileUserAgent)
	if !have.IsZero() {
		req.Header.Set("If-Modified-Since", have.UTC().Format(http.TimeFormat))
	}
	resp, err := ts.client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("download tile: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return nil, true, nil
	default:
		return nil, false, fmt.Errorf("tile server returned status %d", resp.StatusCode)
	}
	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, false, fmt.Errorf("read tile data: %w", err)
	}
	if !bytes.HasPrefix(data, pngMagic) {
		return nil, false, fmt.Errorf("tile server did not return an image")
	}
	return data, false, nil
}

// save writes a tile atomically, so a crash never leaves a half-written file.
// A failure to save is not an error: the tile can still be shown.
func (ts *tileStore) save(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tile-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		os.Remove(tmp.Name())
		return
	}
	if ts.saves.Add(1)%tilePruneEvery == 0 {
		go ts.prune()
	}
}

// touch marks a saved tile as freshly checked.
func (ts *tileStore) touch(path string) {
	n := ts.now()
	_ = os.Chtimes(path, n, n)
}

type tileFile struct {
	path string
	size int64
	mod  time.Time
}

// files lists every saved tile.
func (ts *tileStore) files() []tileFile {
	var out []tileFile
	filepath.WalkDir(ts.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".png" {
			return nil
		}
		if info, err := d.Info(); err == nil {
			out = append(out, tileFile{p, info.Size(), info.ModTime()})
		}
		return nil
	})
	return out
}

// Stats returns how many tiles are saved and their total size in bytes.
func (ts *tileStore) Stats() (count int, bytes int64) {
	for _, f := range ts.files() {
		count++
		bytes += f.size
	}
	return count, bytes
}

// Clear deletes every saved tile.
func (ts *tileStore) Clear() error {
	return os.RemoveAll(ts.dir)
}

// prune deletes the oldest tiles once the cache is over its size limit, bringing
// it down to about 80% so it is not trimmed again straight away.
func (ts *tileStore) prune() {
	if !ts.pruning.CompareAndSwap(false, true) {
		return
	}
	defer ts.pruning.Store(false)

	files := ts.files()
	var total int64
	for _, f := range files {
		total += f.size
	}
	if total <= ts.maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	target := ts.maxBytes / 5 * 4
	for _, f := range files {
		if total <= target {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// formatBytes shows a size the way people read it.
func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}
