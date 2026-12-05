package syncer

import (
	"testing"
	"time"

	"peak/libs/logger"
)

func TestNewFallsBackOnInvalidSyncAt(t *testing.T) {
	s := New(nil, logger.New(false), "not-a-time")
	if s.at != defaultSyncAt {
		t.Fatalf("fallback sync at = %v, want %v", s.at, defaultSyncAt)
	}
	if got := New(nil, logger.New(false), "18:30").at; got != 18*time.Hour+30*time.Minute {
		t.Fatalf("parsed sync at = %v", got)
	}
}

func TestParseSyncAt(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
		ok   bool
	}{
		{"", defaultSyncAt, true},
		{"18:00", 18 * time.Hour, true},
		{"09:05", 9*time.Hour + 5*time.Minute, true},
		{"21:30", 21*time.Hour + 30*time.Minute, true},
		{"25:00", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range cases {
		got, err := parseSyncAt(tc.raw)
		if (err == nil) != tc.ok || (tc.ok && got != tc.want) {
			t.Fatalf("parseSyncAt(%q) = %v, %v; want %v, ok=%v", tc.raw, got, err, tc.want, tc.ok)
		}
	}
}

func TestNextRun(t *testing.T) {
	at := 21 * time.Hour
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before today",
			now:  time.Date(2026, 12, 5, 10, 0, 0, 0, syncZone),
			want: time.Date(2026, 12, 5, 21, 0, 0, 0, syncZone),
		},
		{
			name: "exactly at",
			now:  time.Date(2026, 12, 5, 21, 0, 0, 0, syncZone),
			want: time.Date(2026, 12, 6, 21, 0, 0, 0, syncZone),
		},
		{
			name: "after today",
			now:  time.Date(2026, 12, 5, 22, 30, 0, 0, syncZone),
			want: time.Date(2026, 12, 6, 21, 0, 0, 0, syncZone),
		},
		{
			name: "cross month",
			now:  time.Date(2026, 12, 31, 23, 0, 0, 0, syncZone),
			want: time.Date(2027, 1, 1, 21, 0, 0, 0, syncZone),
		},
	}
	for _, tc := range cases {
		if got := nextRun(tc.now, at); !got.Equal(tc.want) {
			t.Fatalf("%s: nextRun = %v, want %v", tc.name, got, tc.want)
		}
	}
}
