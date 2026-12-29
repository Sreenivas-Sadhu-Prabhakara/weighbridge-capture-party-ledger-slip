package weighbridge

import (
	"encoding/json"
	"testing"
)

func chainOfThree(t *testing.T) *Ledger {
	t.Helper()
	l := New()
	appendDraft(t, l, weigh("Acme", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00"))
	appendDraft(t, l, weigh("Zenith", "KA02", "12000", "4000", DirectionIn, "2026-12-29T10:00"))
	appendDraft(t, l, weigh("Acme", "KA03", "18000", "6000", DirectionOut, "2026-12-29T11:00"))
	return l
}

func TestChainVerifiesWhenIntact(t *testing.T) {
	l := chainOfThree(t)
	v := VerifyChain(l.Entries)
	if !v.OK || v.Count != 3 {
		t.Fatalf("an intact chain did not verify: %+v", v)
	}
}

// A quiet change to a past weighing — the kind a tamper-evident log exists to
// catch — must be reported, naming where it broke. This mutates the SERIALISED
// entry, as a hand-edit of the data file would.
func TestChainCatchesATamperedEntry(t *testing.T) {
	l := chainOfThree(t)

	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk Ledger
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	// Someone edits the second weighing's gross in the file but cannot
	// recompute the sha256 seal.
	onDisk.Entries[1].GrossKg = 99000
	v := VerifyChain(onDisk.Entries)
	if v.OK {
		t.Fatal("a changed gross weight verified as intact")
	}
	if v.BrokenAt != 2 {
		t.Fatalf("broke at entry #%d, want #2", v.BrokenAt)
	}
}

// Cutting an entry out of the middle breaks the links, not just a content hash.
func TestChainCatchesARemovedEntry(t *testing.T) {
	l := chainOfThree(t)
	trimmed := []Entry{l.Entries[0], l.Entries[2]} // drop the middle one
	v := VerifyChain(trimmed)
	if v.OK {
		t.Fatal("a chain with an entry cut out verified as intact")
	}
	if v.BrokenAt != l.Entries[2].Seq {
		t.Fatalf("broke at #%d, want #%d", v.BrokenAt, l.Entries[2].Seq)
	}
}

// The version tag is part of the sealed content, so the same figures sealed
// under a different version produce a different hash. This is what lets a later
// version add a field without making every v1 entry verify as broken.
func TestVersionTagIsPartOfTheSeal(t *testing.T) {
	e := Entry{Seq: 1, Party: "Acme", Vehicle: "KA01", Direction: DirectionIn,
		GrossKg: 20000, TareKg: 5000, WeighedAt: "2026-12-29T09:00", RecordedAt: "r", Version: EntryVersion}
	v1 := hashOf("", e)
	e.Version = "weighment-v2-hypothetical"
	v2 := hashOf("", e)
	if v1 == v2 {
		t.Fatal("the version tag is not part of the hash")
	}
}
