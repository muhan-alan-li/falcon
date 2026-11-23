package db

import (
	"regexp"
	"testing"
	"time"
)

// storedInstant is the only accepted format for a point in time in the store.
var storedInstant = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)

func TestNowUsesStoredFormat(t *testing.T) {
	got := Now()
	if !storedInstant.MatchString(got) {
		t.Fatalf("Now() = %q, want a UTC RFC 3339 second", got)
	}
	if _, err := time.Parse(timeLayout, got); err != nil {
		t.Fatalf("Now() = %q: %v", got, err)
	}
}

func TestParseNowIsUTC(t *testing.T) {
	now := parseNow()
	if now.Location() != time.UTC {
		t.Fatalf("location = %v, want UTC", now.Location())
	}
	if now.Nanosecond() != 0 {
		t.Fatalf("nanoseconds = %d, want 0", now.Nanosecond())
	}
}

// Code compares stored timestamps as strings to find the newest row, so the
// format must not vary between columns.
func TestStoredTimestampsSortAsText(t *testing.T) {
	early := time.Date(2026, 11, 9, 23, 59, 59, 0, time.UTC).Format(timeLayout)
	late := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC).Format(timeLayout)
	if !(early < late) {
		t.Fatalf("text order is wrong: %q then %q", early, late)
	}
	if !storedInstant.MatchString(early) || !storedInstant.MatchString(late) {
		t.Fatalf("format is not stable: %q %q", early, late)
	}
}
