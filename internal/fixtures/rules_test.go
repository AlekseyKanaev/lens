package fixtures

import (
	"testing"
	"time"
)

func TestContactName(t *testing.T) {
	if name := uppercase(trim("  Élodie 雪\t")); name != "ÉLODIE 雪" {
		t.Fatalf("unexpected formatted name %q", name)
	}
}

func TestMaskAccount(t *testing.T) {
	for _, tc := range []struct {
		last int
		want string
	}{
		{2, "AC-***78"},
		{4, "AC-***5678"},
	} {
		got, err := maskAccount("AC-12345678", tc.last)
		if err != nil || got != tc.want {
			t.Fatalf("last=%d: got %q, %v, want %q", tc.last, got, err, tc.want)
		}
	}

	for _, tc := range []struct {
		value string
		last  int
	}{
		{"AC-1234", 4}, // Revealing the entire suffix is forbidden.
		{"AC-12", 4},
		{"AC-12345678", 0},
		{"AC-12345678", 5},
		{"AC-12x45678", 4},
		{"AC-1234é", 2},
		{"12345678", 4},
	} {
		if got, err := maskAccount(tc.value, tc.last); err == nil || got != "" {
			t.Errorf("expected empty result and error for %q with last=%d", tc.value, tc.last)
		}
	}
}

func TestFormatSize(t *testing.T) {
	got, err := formatSize(1536, "KiB", 2)
	if err != nil || got != "1.50 KiB" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, tc := range []struct {
		bytes     int64
		unit      string
		precision int
	}{
		{-1, "KiB", 2},
		{1536, "unknown", 2},
		{1536, "KiB", -1},
		{1536, "MiB", 4},
	} {
		if got, err := formatSize(tc.bytes, tc.unit, tc.precision); err == nil || got != "" {
			t.Errorf("expected empty result and error for %+v", tc)
		}
	}
}

func TestFormatDate(t *testing.T) {
	value := time.Date(2026, 12, 25, 1, 0, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	if got := formatDate(value, "Jan 2, 2006"); got != "Dec 24, 2026" {
		t.Fatalf("got %q", got)
	}
}
