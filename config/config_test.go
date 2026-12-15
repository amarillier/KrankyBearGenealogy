package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveMissingRecentDatabases(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept.db")
	os.WriteFile(kept, []byte("x"), 0o644)
	gone1, gone2 := filepath.Join(dir, "gone1.db"), filepath.Join(dir, "sub", "gone2.db")

	c := &Config{RecentDatabases: []string{gone1, kept, gone2}}
	missing := c.MissingRecentDatabases(os.Stat)
	if len(missing) != 2 || missing[0] != gone1 || missing[1] != gone2 {
		t.Fatalf("missing = %v", missing)
	}
	c.RemoveRecentDatabases(missing)
	if len(c.RecentDatabases) != 1 || c.RecentDatabases[0] != kept {
		t.Errorf("recent = %v, want only the existing file, order kept", c.RecentDatabases)
	}
	if len(c.MissingRecentDatabases(os.Stat)) != 0 {
		t.Errorf("nothing should be missing now")
	}
}
