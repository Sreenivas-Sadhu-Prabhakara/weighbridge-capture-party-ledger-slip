package weighbridge

import "testing"

// A weight typed with a comma must be read as a thousands grouping or refused —
// never silently stripped, which is how 1,5 becomes 15 and 80,50 becomes 8050.
func TestParseKgCommaHandling(t *testing.T) {
	good := map[string]int{
		"12340":    12340,
		"12,340":   12340,  // international
		"100,000":  100000, // international
		"934,567":  934567, // international
		"1,00,000": 100000, // Indian
		"9,34,567": 934567, // Indian
		"0":        0,
		"  540  ":  540,
	}
	for in, want := range good {
		got, err := ParseKg(in)
		if err != nil {
			t.Errorf("ParseKg(%q) errored: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseKg(%q) = %d, want %d", in, got, want)
		}
	}

	bad := []string{
		"1,5",      // mistyped decimal, not a grouping
		"80,50",    // decimal comma
		"1,00,00",  // the real catalogue bug: neither grouping
		"12,34",    // dangling two-digit group with no three-group
		"1,2345",   // wrong international grouping
		"12.5",     // a decimal — weighbridge reads whole kg
		"12,340.5", // decimal point present
		"abc",
		"",
		"-40",
		"12,,340",
		",340",
	}
	for _, in := range bad {
		if got, err := ParseKg(in); err == nil {
			t.Errorf("ParseKg(%q) = %d, want an error", in, got)
		}
	}
}

// Over the cap is a slipped digit, not a lorry.
func TestParseKgCap(t *testing.T) {
	if _, err := ParseKg("2000000"); err == nil {
		t.Error("a weight past the cap was accepted")
	}
	if _, err := ParseKg("1000000"); err != nil {
		t.Errorf("a weight at the cap was refused: %v", err)
	}
}

// Every value the tool itself formats must read back through the same parser
// unchanged — the round-trip the catalogue warns about.
func TestFormatKgRoundTrips(t *testing.T) {
	for _, n := range []int{0, 7, 540, 12340, 100000, 934567, 999999, 1000000} {
		got, err := ParseKg(FormatKg(n))
		if err != nil {
			t.Errorf("ParseKg(FormatKg(%d)=%q) errored: %v", n, FormatKg(n), err)
			continue
		}
		if got != n {
			t.Errorf("round-trip of %d gave %q -> %d", n, FormatKg(n), got)
		}
	}
}

func TestOnDivision(t *testing.T) {
	cases := []struct {
		weight, div int
		want        bool
	}{
		{12340, 20, true},
		{12345, 20, false},
		{12340, 10, true},
		{12345, 10, false},
		{12345, 0, true},  // no division recorded: nothing to check against
		{12345, -5, true}, // same
		{0, 20, true},
	}
	for _, c := range cases {
		if got := OnDivision(c.weight, c.div); got != c.want {
			t.Errorf("OnDivision(%d, %d) = %v, want %v", c.weight, c.div, got, c.want)
		}
	}
}
