package ui

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"genealogy/store"
)

func TestPasswordStrength(t *testing.T) {
	cases := []struct {
		pw      string
		level   int
		ok      bool
		mustTip string // a tip that must be present ("" = none required)
		noTip   string // a tip that must be absent
	}{
		{"", 0, false, "at least 4", ""},
		{"abc", 0, false, "at least 4", ""},
		{"4444", 1, true, "8 or more", ""}, // a PIN is allowed but weak
		{"1234", 1, true, "Mix upper and lower", ""},
		{"abcdefg", 1, true, "8 or more", ""},
		{"password", 1, true, "very common", ""}, // long enough, still weak
		{"PASSWORD", 1, true, "very common", ""},
		{"abcdefgh", 1, true, "Add a number", ""}, // 8 chars but one class
		{"abcdefg1", 2, true, "Mix upper and lower", "Add a number"},
		{"Abcdefg1", 3, true, "Add a symbol", "Add a number"},
		{"Abcdef1!", 3, true, "", "Add a symbol"},
		{"Correct-Horse-9", 4, true, "", "Add a symbol"},
		{"päss wörd 日本 9X", 4, true, "", ""}, // unicode counts
	}
	for _, c := range cases {
		got := passwordStrength(c.pw)
		if got.Level != c.level || got.OK() != c.ok {
			t.Errorf("%q: level %d ok=%v (%s), want level %d ok=%v", c.pw, got.Level, got.OK(), got.Label, c.level, c.ok)
		}
		joined := strings.Join(got.Tips, "|")
		if c.mustTip != "" && !strings.Contains(joined, c.mustTip) {
			t.Errorf("%q: tips %q should contain %q", c.pw, joined, c.mustTip)
		}
		if c.noTip != "" && strings.Contains(joined, c.noTip) {
			t.Errorf("%q: tips %q should not contain %q", c.pw, joined, c.noTip)
		}
	}
	// A strong password has nothing left to suggest
	if tips := passwordStrength("Correct-Horse-9!").Tips; len(tips) != 0 {
		t.Errorf("strong password still has tips: %v", tips)
	}
	if got := passwordStrength("4444"); got.Label != "Weak" {
		t.Errorf("label = %q", got.Label)
	}
}

func TestDescribeOpenError(t *testing.T) {
	if got := describeOpenError(store.ErrWrongPassword); !strings.Contains(got, "Incorrect password") {
		t.Errorf("wrong password: %q", got)
	}
	if got := describeOpenError(fmt.Errorf("wrapped: %w", store.ErrWrongPassword)); !strings.Contains(got, "Incorrect password") {
		t.Errorf("wrapped wrong password: %q", got)
	}
	if got := describeOpenError(store.ErrNoFTS5); !strings.Contains(got, "sqlite_fts5") {
		t.Errorf("no FTS5 should explain the build tag: %q", got)
	}
	if got := describeOpenError(errors.New("disk on fire")); !strings.Contains(got, "disk on fire") {
		t.Errorf("other errors keep their text: %q", got)
	}
	if got := describeOpenError(nil); got != "" {
		t.Errorf("nil error: %q", got)
	}
}

func TestWindowTitleFor(t *testing.T) {
	if got := windowTitleFor("/data/family.db", false); got != "KrankyBear Genealogy - family.db" {
		t.Errorf("plain: %q", got)
	}
	if got := windowTitleFor("/data/family.db", true); got != "KrankyBear Genealogy - family.db 🔒" {
		t.Errorf("protected: %q", got)
	}
}

func TestMediaTempFiles(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))

	path, err := writeMediaTempFile(".pdf", []byte("%PDF secret"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, ".pdf") || !strings.HasPrefix(path, mediaTempDir()) {
		t.Errorf("unexpected path %q (dir %q)", path, mediaTempDir())
	}
	if data, _ := os.ReadFile(path); string(data) != "%PDF secret" {
		t.Errorf("content = %q", data)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("file mode %v, want 0600", info.Mode().Perm())
		}
		if info, _ := os.Stat(mediaTempDir()); info.Mode().Perm() != 0o700 {
			t.Errorf("folder mode %v, want 0700", info.Mode().Perm())
		}
	}
	second, _ := writeMediaTempFile(".jpg", []byte("x"))
	if second == path {
		t.Error("temp files must be unique")
	}

	cleanupMediaTemp()
	for _, p := range []string{path, second, mediaTempDir()} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s was not cleaned up", p)
		}
	}
	cleanupMediaTemp() // harmless when there is nothing to remove
}
