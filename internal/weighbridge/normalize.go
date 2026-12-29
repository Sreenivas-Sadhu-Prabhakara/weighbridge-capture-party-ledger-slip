package weighbridge

import "strings"

// One party written two ways is the quiet way a weight ledger goes wrong:
// "Acme Steels", "ACME STEELS", "Acme-Steels" and "acme  steels" are one
// customer, and if the tool treats them as four the party's total reads low and
// a reconciliation that should balance does not. The fix is in two parts, and
// both matter.
//
//   - NormKey folds away the differences that are never meaningful — case,
//     spaces and punctuation — so those four spellings become one ledger line.
//     Totals are grouped on this key, never on the raw text.
//   - LookAlikes then finds the pairs that are *nearly* the same — "Acme Steel"
//     and "Acme Steels", "KA 01 AB 1234" and "KA01AB1234" — and shows them side
//     by side, because the tool cannot know whether they are one party or two
//     and only the operator can. It never silently merges them.

// NormKey folds a name to its matching key: lower case, with everything that is
// not a letter or a digit removed. A key is for matching only and is never
// shown; the display name keeps the operator's own spelling.
func NormKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LookAlikePair is two display names that normalise to nearly the same key.
type LookAlikePair struct {
	A string `json:"a"`
	B string `json:"b"`
}

// LookAlikes finds pairs of names that are suspiciously close once folded, so
// the operator can decide whether they are the same party. The input is the
// display names actually in use (one per distinct key). It is quadratic in the
// number of names, which is fine: a weighbridge has tens of parties, not
// thousands, and the caller caps it.
func LookAlikes(names []string) []LookAlikePair {
	type keyed struct {
		name string
		key  string
	}
	seen := map[string]bool{}
	var items []keyed
	for _, n := range names {
		k := NormKey(n)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		items = append(items, keyed{name: n, key: k})
	}
	var out []LookAlikePair
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if nearly(items[i].key, items[j].key) {
				out = append(out, LookAlikePair{A: items[i].name, B: items[j].name})
			}
		}
	}
	return out
}

// nearly reports whether two distinct keys are close enough to be worth a
// second look: within two edits of each other, or one a prefix of the other (a
// trailing "pvtltd", "steels" or "ltd" added to the same stem). Keys this short
// are too noisy to compare, so a minimum length guards against false alarms.
func nearly(a, b string) bool {
	if a == b {
		return false
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return true
	}
	return editDistanceWithin(a, b, 2)
}

// editDistanceWithin reports whether the Levenshtein distance between a and b is
// at most max. It stops early once the best possible distance exceeds max, so
// two long unrelated strings cost little.
func editDistanceWithin(a, b string, max int) bool {
	la, lb := len(a), len(b)
	if la-lb > max || lb-la > max {
		return false
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		best := curr[0]
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min3(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
			if curr[j] < best {
				best = curr[j]
			}
		}
		if best > max {
			return false
		}
		prev, curr = curr, prev
	}
	return prev[lb] <= max
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
