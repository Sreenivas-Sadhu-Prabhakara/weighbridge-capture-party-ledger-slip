package weighbridge

import (
	"testing"
	"time"
)

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Error("2026-02-30 was accepted")
	}
	if _, err := ParseDate("not-a-date"); err == nil {
		t.Error("a non-date was accepted")
	}
	d, err := ParseDate("")
	if err != nil || !d.Zero() {
		t.Errorf("an empty date should be the zero date with no error, got %v %v", d, err)
	}
	d, err = ParseDate("2026-12-29")
	if err != nil || d.String() != "2026-12-29" {
		t.Errorf("round-trip of a date failed: %v %v", d, err)
	}
}

func TestAddMonthsClampsShortMonths(t *testing.T) {
	// A certificate dated 30 November plus 12 months is 30 November next year.
	if got := AddMonths(MustParseDate("2025-11-30"), 12); got.String() != "2026-11-30" {
		t.Errorf("12 months from 2025-11-30 = %s", got)
	}
	// 31 January plus one month clamps to the end of February, and a leap year
	// gives the 29th.
	if got := AddMonths(MustParseDate("2028-01-31"), 1); got.String() != "2028-02-29" {
		t.Errorf("1 month from 2028-01-31 = %s, want 2028-02-29", got)
	}
	if got := AddMonths(MustParseDate("2027-01-31"), 1); got.String() != "2027-02-28" {
		t.Errorf("1 month from 2027-01-31 = %s, want 2027-02-28", got)
	}
}

func TestDaysBetween(t *testing.T) {
	a := MustParseDate("2026-12-01")
	b := MustParseDate("2026-12-31")
	if got := DaysBetween(a, b); got != 30 {
		t.Errorf("DaysBetween = %d, want 30", got)
	}
	if got := DaysBetween(b, a); got != -30 {
		t.Errorf("DaysBetween reversed = %d, want -30", got)
	}
	// Across a leap-year February, the count is exact.
	if got := DaysBetween(MustParseDate("2028-02-28"), MustParseDate("2028-03-01")); got != 2 {
		t.Errorf("across the leap day = %d, want 2", got)
	}
}

func TestParseStamp(t *testing.T) {
	s, err := ParseStamp("2026-12-29T14:30")
	if err != nil || s.String() != "2026-12-29T14:30" {
		t.Fatalf("ParseStamp minute: %v %v", s, err)
	}
	if s.Day() != "2026-12-29" {
		t.Errorf("Day = %q", s.Day())
	}
	if s.Year() != 2026 {
		t.Errorf("Year = %d", s.Year())
	}
	// Seconds are accepted and dropped to the minute.
	s, err = ParseStamp("2026-12-29T14:30:45")
	if err != nil || s.String() != "2026-12-29T14:30" {
		t.Errorf("ParseStamp second: %v %v", s, err)
	}
	for _, bad := range []string{"", "2026-12-29", "14:30", "2026-13-01T00:00", "nonsense"} {
		if _, err := ParseStamp(bad); err == nil {
			t.Errorf("ParseStamp(%q) was accepted", bad)
		}
	}
}

func TestNowStampIsCurrent(t *testing.T) {
	got := NowStamp()
	want := time.Now().Format("2006-01-02")
	if got.Day() != want {
		t.Errorf("NowStamp day = %q, want %q", got.Day(), want)
	}
}
