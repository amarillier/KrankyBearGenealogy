package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDatabaseStatsIdentifyACopy(t *testing.T) { eachEngine(t, testDatabaseStatsIdentifyACopy) }

func testDatabaseStatsIdentifyACopy(t *testing.T, s *Store) {
	// An empty database has no activity to report
	empty, err := s.GetDatabaseStats()
	if err != nil {
		t.Fatal(err)
	}
	if empty.TotalEvents != 0 || !empty.LastEventAdded.IsZero() {
		t.Errorf("empty database: %+v", empty)
	}

	p := mustPerson(t, s, "Allan", "Smith")
	for _, place := range []string{"Alpharetta", "Toledo"} {
		if err := s.CreateEvent(&Event{PersonID: p.ID, Type: "Residence", Place: place}); err != nil {
			t.Fatal(err)
		}
	}

	st, err := s.GetDatabaseStats()
	if err != nil {
		t.Fatal(err)
	}
	if st.TotalEvents != 2 || st.TotalPeople != 1 {
		t.Errorf("counts: %+v", st)
	}
	if st.Path == "" || filepath.Base(st.Path) == "" || st.FileModified.IsZero() {
		t.Errorf("file details missing: path=%q modified=%v", st.Path, st.FileModified)
	}
	// SQLite stamps CURRENT_TIMESTAMP in UTC; it must be read as just now, not hours off
	for name, got := range map[string]time.Time{"LastEventAdded": st.LastEventAdded, "LastChange": st.LastChange} {
		if d := time.Since(got); d < -time.Minute || d > time.Minute {
			t.Errorf("%s = %v, which is %v from now", name, got, d)
		}
	}
}

func TestParseDBTime(t *testing.T) {
	want := time.Date(2026, 12, 15, 11, 30, 5, 0, time.UTC)
	for _, in := range []interface{}{
		"2026-12-15 11:30:05",
		"2026-12-15T11:30:05Z",
		"2026-12-15 11:30:05+00:00",
		"2026-12-15 11:30:05 +0000 UTC",
		"2026-12-15 11:30:05 +0000 UTC m=+0.001234",
		[]byte("2026-12-15 11:30:05"),
		want,
	} {
		if got := parseDBTime(in); !got.Equal(want) {
			t.Errorf("parseDBTime(%v) = %v, want %v", in, got, want)
		}
	}
	if got := parseDBTime("2026-12-15"); got.IsZero() || got.UTC().Day() != 15 && got.Day() != 15 {
		t.Errorf("date only: %v", got)
	}
	for _, bad := range []interface{}{nil, "", "not a date", 42} {
		if !parseDBTime(bad).IsZero() {
			t.Errorf("parseDBTime(%v) should be zero", bad)
		}
	}
}
