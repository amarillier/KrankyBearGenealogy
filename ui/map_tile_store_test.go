package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func tilePNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeTileServer serves a PNG, counts requests, and answers conditional requests with 304.
type fakeTileServer struct {
	*httptest.Server
	requests, conditional atomic.Int32
	status                atomic.Int32 // 0 = normal
}

func newFakeTileServer(t *testing.T, data []byte) *fakeTileServer {
	f := &fakeTileServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if r.Header.Get("User-Agent") != tileUserAgent {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		if code := int(f.status.Load()); code != 0 {
			w.WriteHeader(code)
			return
		}
		if r.Header.Get("If-Modified-Since") != "" {
			f.conditional.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(data)
	}))
	t.Cleanup(f.Close)
	return f
}

func testTileStore(t *testing.T, srv *fakeTileServer) *tileStore {
	ts := newTileStore(filepath.Join(t.TempDir(), "tiles"))
	ts.urlFor = func(x, y, zoom int) string { return fmt.Sprintf("%s/%d/%d/%d.png", srv.URL, zoom, x, y) }
	return ts
}

func TestTileStoreSavesAndReuses(t *testing.T) {
	srv := newFakeTileServer(t, tilePNG(t))
	ts := testTileStore(t, srv)

	first, err := ts.Get(5, 6, 7)
	if err != nil || !bytes.HasPrefix(first, pngMagic) {
		t.Fatalf("first get: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ts.dir, "7", "5", "6.png")); err != nil {
		t.Errorf("tile was not saved where expected: %v", err)
	}

	// Served from disk with the server gone entirely
	srv.Close()
	second, err := ts.Get(5, 6, 7)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("second get should come from disk: %v", err)
	}
	if srv.requests.Load() != 1 {
		t.Errorf("server was asked %d times, want 1", srv.requests.Load())
	}
}

func TestTileStoreRechecksStaleTiles(t *testing.T) {
	srv := newFakeTileServer(t, tilePNG(t))
	ts := testTileStore(t, srv)
	if _, err := ts.Get(1, 2, 3); err != nil {
		t.Fatal(err)
	}
	path := ts.path(1, 2, 3)
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	if _, err := ts.Get(1, 2, 3); err != nil {
		t.Fatal(err)
	}
	if srv.conditional.Load() != 1 {
		t.Errorf("a stale tile should be re-checked with a conditional request, got %d", srv.conditional.Load())
	}
	if st, _ := os.Stat(path); time.Since(st.ModTime()) > time.Hour {
		t.Errorf("a tile the server confirmed unchanged should be marked fresh again")
	}

	// Now fresh: no further request
	before := srv.requests.Load()
	if _, err := ts.Get(1, 2, 3); err != nil || srv.requests.Load() != before {
		t.Errorf("a freshly checked tile should not ask the server again")
	}
}

func TestTileStoreWorksOffline(t *testing.T) {
	srv := newFakeTileServer(t, tilePNG(t))
	ts := testTileStore(t, srv)
	if _, err := ts.Get(1, 1, 1); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	os.Chtimes(ts.path(1, 1, 1), old, old)

	srv.Close() // offline

	if data, err := ts.Get(1, 1, 1); err != nil || !bytes.HasPrefix(data, pngMagic) {
		t.Errorf("an old saved tile should still be shown offline: %v", err)
	}
	if _, err := ts.Get(9, 9, 9); err == nil {
		t.Errorf("a tile that was never saved cannot be shown offline")
	}
}

func TestTileStoreServerErrorsAndDamagedFiles(t *testing.T) {
	srv := newFakeTileServer(t, tilePNG(t))
	ts := testTileStore(t, srv)

	srv.status.Store(http.StatusTooManyRequests)
	if _, err := ts.Get(2, 2, 2); err == nil {
		t.Errorf("a refused request with nothing saved should be an error")
	}
	if _, err := os.Stat(ts.path(2, 2, 2)); err == nil {
		t.Errorf("a failed download must not leave a file behind")
	}

	// A damaged saved tile is replaced rather than shown
	srv.status.Store(0)
	path := ts.path(3, 3, 3)
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("not a png"), 0o644)
	data, err := ts.Get(3, 3, 3)
	if err != nil || !bytes.HasPrefix(data, pngMagic) {
		t.Errorf("damaged tile should be fetched again: %v", err)
	}
}

func TestTileStorePrunesOldestAndClears(t *testing.T) {
	srv := newFakeTileServer(t, tilePNG(t))
	ts := testTileStore(t, srv)
	for x := 0; x < 10; x++ {
		if _, err := ts.Get(x, 0, 4); err != nil {
			t.Fatal(err)
		}
		// Older tiles have smaller x
		mod := time.Now().Add(time.Duration(x-20) * time.Hour)
		os.Chtimes(ts.path(x, 0, 4), mod, mod)
	}
	count, size := ts.Stats()
	if count != 10 || size == 0 {
		t.Fatalf("stats = %d tiles, %d bytes", count, size)
	}

	ts.maxBytes = size / 2 // keep only about half
	ts.prune()
	left, _ := ts.Stats()
	if left >= 10 || left == 0 {
		t.Fatalf("prune left %d tiles", left)
	}
	if _, err := os.Stat(ts.path(0, 0, 4)); err == nil {
		t.Errorf("the oldest tile should have been removed first")
	}
	if _, err := os.Stat(ts.path(9, 0, 4)); err != nil {
		t.Errorf("the newest tile should have been kept")
	}

	if err := ts.Clear(); err != nil {
		t.Fatal(err)
	}
	if n, _ := ts.Stats(); n != 0 {
		t.Errorf("%d tiles left after Clear", n)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{512: "512 bytes", 2048: "2 KB", 5 << 20: "5.0 MB", 3 << 30: "3.0 GB"}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
