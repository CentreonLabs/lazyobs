package main

import (
	"testing"
	"time"
)

func TestParseUntil(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local)
	if got, err := parseUntil("18:00", now); err != nil || !got.Equal(time.Date(2026, 12, 1, 18, 0, 0, 0, time.Local)) {
		t.Errorf("18:00 = %v, %v", got, err)
	}
	if got, err := parseUntil("", now); err != nil || !got.Equal(now.Add(8*time.Hour)) {
		t.Errorf("default = %v, %v", got, err)
	}
	if got, err := parseUntil("2026-12-02T08:00:00Z", now); err != nil || got.Unix() != time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("RFC 3339 = %v, %v", got, err)
	}
	for _, bad := range []string{"08:00", "2026-11-30T08:00:00Z", "tonight", "25:00"} {
		if _, err := parseUntil(bad, now); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}
