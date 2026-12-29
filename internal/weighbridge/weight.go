package weighbridge

import (
	"fmt"
	"strconv"
	"strings"
)

// Weights are whole kilograms, held as an int. A weighbridge reads in whole
// kilograms stepped by its scale interval (10, 20 or 50 kg are usual), so a
// kilogram is the smallest unit this tool needs and an integer holds it
// exactly. Nothing here is ever a binary float: a net weight a party is billed
// on and a regulator reconciles must be the same number every time it is read.
//
// The unit is kilograms everywhere — in the data model, in the API and in the
// interface. There is one place to change that and there is not going to be a
// second.

// MaxKg caps a single weight so a slipped digit (12340 typed as 123400) shows
// up as a refusal rather than as a hundred-tonne lorry. The largest road
// weighbridges run to about 120 tonnes; a thousand tonnes is comfortably past
// anything real and still catches a fat-finger.
const MaxKg = 1_000_000

// ParseKg reads a whole number of kilograms from what a person typed.
//
// A weight is whole kilograms, so a decimal point or a decimal comma is
// refused rather than silently truncated. A thousands separator is accepted,
// but only when it is a well-formed grouping — either the international
// 1,234,567 or the Indian 1,23,456 — because a lone stray comma is far more
// likely a mistyped decimal (80,50 meaning 80.50) than a thousands mark, and
// stripping every comma turns 1,5 into 15 and 80,50 into 8050. Anything that is
// not one of those two groupings is refused, naming what was typed.
func ParseKg(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("enter a weight in kilograms")
	}
	if strings.ContainsAny(s, ".") {
		return 0, fmt.Errorf("%q has a decimal point — a weighbridge reads whole kilograms, so enter a whole number", raw)
	}
	digits := s
	if strings.Contains(s, ",") {
		if !wellGrouped(s) {
			return 0, fmt.Errorf("%q is not a plain number — use digits only, or a proper thousands grouping like 12,340 or 1,00,000", raw)
		}
		digits = strings.ReplaceAll(s, ",", "")
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number of kilograms", raw)
	}
	if n < 0 {
		return 0, fmt.Errorf("a weight cannot be negative")
	}
	if n > MaxKg {
		return 0, fmt.Errorf("%d kg is past this tool's limit of %d kg — check for a slipped digit", n, MaxKg)
	}
	return n, nil
}

// wellGrouped reports whether s is a comma grouping this tool accepts: the
// international 1,234,567 (first group 1–3 digits, every later group exactly 3)
// or the Indian 1,23,45,678 (first group 1–3, middle groups exactly 2, the last
// group exactly 3). It is deliberately strict: a single comma that fits neither
// is a refusal, not a guess.
func wellGrouped(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || !allDigits(p) {
			return false
		}
	}
	if len(parts[0]) < 1 || len(parts[0]) > 3 {
		return false
	}
	rest := parts[1:]
	international := true
	for _, p := range rest {
		if len(p) != 3 {
			international = false
			break
		}
	}
	if international {
		return true
	}
	// Indian grouping: last group of three, every group between the first and
	// the last of exactly two.
	if len(rest[len(rest)-1]) != 3 {
		return false
	}
	for _, p := range rest[:len(rest)-1] {
		if len(p) != 2 {
			return false
		}
	}
	return true
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// FormatKg renders a weight with international thousands grouping, for reading
// only. It is never fed back into ParseKg: a value the tool writes into a form
// goes in as plain digits so it reads back through the same parser unchanged.
func FormatKg(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if neg {
		return "-" + out
	}
	return out
}

// OnDivision reports whether a weight lands on the weighbridge's scale
// interval. A reading that is not a multiple of the division either came off a
// different instrument or was transcribed wrongly, and the board flags it — it
// does not silently treat an off-step figure as a clean one. A division of zero
// or less means the owner has not recorded one, so there is nothing to check
// against and the answer is true.
func OnDivision(weight, division int) bool {
	if division <= 0 {
		return true
	}
	return weight%division == 0
}
