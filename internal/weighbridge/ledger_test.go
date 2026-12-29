package weighbridge

import (
	"fmt"
	"testing"
)

// appendDraft mimics what the store does: prepare the entry against the current
// ledger, then append it. It fails the test on a rejected draft.
func appendDraft(t *testing.T, l *Ledger, d Draft) Entry {
	t.Helper()
	e, _, err := l.Prepare(d, l.NextSeq(), l.Tip(), "2026-12-29T00:00:00Z")
	if err != nil {
		t.Fatalf("Prepare(%+v) errored: %v", d, err)
	}
	l.Entries = append(l.Entries, e)
	return e
}

func weigh(party, vehicle, gross, tare, dir, when string) Draft {
	return Draft{Party: party, Vehicle: vehicle, Material: "scrap", Direction: dir, Gross: gross, Tare: tare, WeighedAt: when}
}

// Net is gross minus tare, exactly, and the gross and tare must not have been
// swapped — a tare heavier than the gross is refused, never billed as a
// negative or an absolute value.
func TestNetAndSwappedWeights(t *testing.T) {
	l := New()
	e := appendDraft(t, l, weigh("Acme", "KA01AB1234", "26340", "9340", DirectionIn, "2026-12-29T09:00"))
	if e.NetKg() != 17000 {
		t.Fatalf("net = %d, want 17000", e.NetKg())
	}
	// gross <= tare is refused.
	if _, _, err := l.Prepare(weigh("Acme", "KA01AB1234", "9000", "9000", DirectionIn, "2026-12-29T09:00"), l.NextSeq(), l.Tip(), "r"); err == nil {
		t.Error("a zero net (gross equals tare) was accepted")
	}
	if _, _, err := l.Prepare(weigh("Acme", "KA01AB1234", "9000", "12000", DirectionIn, "2026-12-29T09:00"), l.NextSeq(), l.Tip(), "r"); err == nil {
		t.Error("a tare heavier than the gross was accepted")
	}
}

func TestPartyAndVehicleRequired(t *testing.T) {
	l := New()
	if _, _, err := l.Prepare(weigh("", "KA01", "100", "10", DirectionIn, "2026-12-29T09:00"), 1, "", "r"); err == nil {
		t.Error("a weighing with no party was accepted")
	}
	if _, _, err := l.Prepare(weigh("Acme", "", "100", "10", DirectionIn, "2026-12-29T09:00"), 1, "", "r"); err == nil {
		t.Error("a weighing with no vehicle was accepted")
	}
	if _, _, err := l.Prepare(Draft{Party: "A", Vehicle: "B", Direction: "sideways", Gross: "100", Tare: "10", WeighedAt: "2026-12-29T09:00"}, 1, "", "r"); err == nil {
		t.Error("an unknown direction was accepted")
	}
}

func TestCapacityRefusedOffDivisionWarned(t *testing.T) {
	l := New()
	l.Settings.CapacityKg = 60000
	l.Settings.DivisionKg = 20
	if _, _, err := l.Prepare(weigh("Acme", "KA01", "70000", "10000", DirectionIn, "2026-12-29T09:00"), 1, "", "r"); err == nil {
		t.Error("a gross over capacity was accepted")
	}
	// Off the 20 kg division: accepted, but warned.
	_, warnings, err := l.Prepare(weigh("Acme", "KA01", "26345", "9340", DirectionIn, "2026-12-29T09:00"), 1, "", "r")
	if err != nil {
		t.Fatalf("an off-division reading was refused outright: %v", err)
	}
	if len(warnings) == 0 {
		t.Error("an off-division gross produced no warning")
	}
}

// A mistake is corrected by a new entry that supersedes the old one. The old
// entry stays on the log; the new one takes its place in every total; and the
// result does not depend on the order the entries were recorded in.
func TestCorrectionSupersedesAndReplays(t *testing.T) {
	l := New()
	orig := appendDraft(t, l, weigh("Acme", "KA01", "26340", "9340", DirectionIn, "2026-12-29T09:00")) // net 17000
	appendDraft(t, l, weigh("Zenith", "KA02", "15000", "5000", DirectionIn, "2026-12-29T10:00"))       // net 10000

	// Correct the first weighing: the gross was really 27340.
	corr := Draft{Party: "Acme", Vehicle: "KA01", Material: "scrap", Direction: DirectionIn,
		Gross: "27340", Tare: "9340", WeighedAt: "2026-12-29T09:00", Supersedes: orig.Seq, Reason: "gross re-read"}
	appendDraft(t, l, corr) // net 18000, supersedes #1

	eff := l.EffectiveEntries()
	if len(eff) != 2 {
		t.Fatalf("effective entries = %d, want 2 (the correction and Zenith)", len(eff))
	}
	// The original is still on the log, marked superseded.
	if len(l.Entries) != 3 {
		t.Fatalf("the log holds %d entries, want 3 — nothing is ever removed", len(l.Entries))
	}
	rows := l.Rows()
	var origRow *Row
	for i := range rows {
		if rows[i].Entry.Seq == orig.Seq {
			origRow = &rows[i]
		}
	}
	if origRow == nil || origRow.Effective || origRow.SupersededBy == 0 {
		t.Fatalf("the original is not shown as superseded: %+v", origRow)
	}

	// A correction cannot point at an already-corrected entry.
	if _, _, err := l.Prepare(Draft{Party: "Acme", Vehicle: "KA01", Gross: "28000", Tare: "9340",
		WeighedAt: "2026-12-29T09:00", Supersedes: orig.Seq, Reason: "again"}, l.NextSeq(), l.Tip(), "r"); err == nil {
		t.Error("correcting an already-superseded entry was accepted")
	}

	ledger := l.PartyLedger()
	acme := findParty(ledger.Lines, "Acme")
	if acme == nil || acme.NetKg != 18000 {
		t.Fatalf("Acme net = %v, want 18000 (the corrected figure)", acme)
	}
}

// Replaying must be order-independent: a correction recorded late gives exactly
// the totals it would have in order. (Catalogue trap 16.)
func TestReplayOrderIndependent(t *testing.T) {
	build := func(order []int) int {
		l := New()
		drafts := []Draft{
			weigh("Acme", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00"),  // #1 net 15000
			weigh("Acme", "KA01", "12000", "4000", DirectionOut, "2026-12-29T10:00"), // #2 net 8000
		}
		// Record both, then correct #1 — but shuffle the physical order of the
		// slice afterwards to prove totals do not read off position.
		o1 := appendDraft(t, l, drafts[0])
		appendDraft(t, l, drafts[1])
		appendDraft(t, l, Draft{Party: "Acme", Vehicle: "KA01", Direction: DirectionIn,
			Gross: "21000", Tare: "5000", WeighedAt: "2026-12-29T09:00", Supersedes: o1.Seq, Reason: "re-read"})
		// Reorder the stored slice per the test's permutation.
		reordered := make([]Entry, len(order))
		for i, idx := range order {
			reordered[i] = l.Entries[idx]
		}
		l.Entries = reordered
		acme := findParty(l.PartyLedger().Lines, "Acme")
		if acme == nil {
			t.Fatal("Acme vanished after reordering")
		}
		return acme.NetKg
	}
	inOrder := build([]int{0, 1, 2})
	shuffled := build([]int{2, 0, 1})
	reversed := build([]int{2, 1, 0})
	// corrected #1 (16000) + #2 (8000) = 24000
	if inOrder != 24000 {
		t.Fatalf("in-order total = %d, want 24000", inOrder)
	}
	if shuffled != inOrder || reversed != inOrder {
		t.Fatalf("totals depend on order: in-order %d, shuffled %d, reversed %d", inOrder, shuffled, reversed)
	}
}

// A plain cancellation removes a weighing's net and carries no replacement.
func TestCancellation(t *testing.T) {
	l := New()
	a := appendDraft(t, l, weigh("Acme", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00")) // net 15000
	appendDraft(t, l, Draft{Supersedes: a.Seq, Void: true, Reason: "lorry never loaded",
		Party: "Acme", Vehicle: "KA01", WeighedAt: "2026-12-29T09:05"})
	if len(l.EffectiveEntries()) != 0 {
		t.Fatalf("a cancelled weighing still counts: %d effective", len(l.EffectiveEntries()))
	}
	if len(l.PartyLedger().Lines) != 0 {
		t.Fatal("a cancelled party still shows a line")
	}
	// A cancellation needs a reason and a target.
	if _, _, err := l.Prepare(Draft{Void: true, Party: "Acme", Vehicle: "KA01", WeighedAt: "2026-12-29T09:00"}, l.NextSeq(), l.Tip(), "r"); err == nil {
		t.Error("a cancellation with no target was accepted")
	}
}

// Party spellings that differ only in case, spacing or punctuation are ONE
// party; names that are merely close are flagged, not merged.
func TestPartyFoldingAndLookAlikes(t *testing.T) {
	l := New()
	appendDraft(t, l, weigh("Acme Steels", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00"))  // 15000
	appendDraft(t, l, weigh("ACME  STEELS", "KA02", "12000", "4000", DirectionIn, "2026-12-29T10:00")) // 8000, same party
	appendDraft(t, l, weigh("Acme-Steels", "KA03", "10000", "3000", DirectionIn, "2026-12-29T11:00"))  // 7000, same party
	appendDraft(t, l, weigh("Acme Steel", "KA04", "9000", "4000", DirectionIn, "2026-12-29T12:00"))    // 5000, look-alike

	ledger := l.PartyLedger()
	// The three identical-after-folding spellings are one line; the near-miss is a second.
	if len(ledger.Lines) != 2 {
		t.Fatalf("party lines = %d, want 2 (one folded group + one look-alike): %+v", len(ledger.Lines), ledger.Lines)
	}
	top := ledger.Lines[0]
	if top.NetKg != 30000 || top.Count != 3 {
		t.Fatalf("the folded party line = %+v, want 30000 kg over 3 weighings", top)
	}
	if len(ledger.LookAlikes) == 0 {
		t.Fatal("'Acme Steel' and 'Acme Steels' were not flagged as look-alikes")
	}
}

func TestDailyReconciliation(t *testing.T) {
	l := New()
	appendDraft(t, l, weigh("Acme", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00"))  // 15000 in
	appendDraft(t, l, weigh("Acme", "KA01", "12000", "4000", DirectionOut, "2026-12-29T15:00")) // 8000 out
	appendDraft(t, l, weigh("Zenith", "KA02", "9000", "3000", DirectionIn, "2026-12-30T09:00")) // different day

	r := l.Reconciliation("2026-12-29")
	if r.Count != 2 || r.TotalNetKg != 23000 {
		t.Fatalf("29 Dec reconciliation = %+v, want 2 weighings totalling 23000", r)
	}
	if r.InNetKg != 15000 || r.OutNetKg != 8000 {
		t.Fatalf("in/out split = %d/%d, want 15000/8000", r.InNetKg, r.OutNetKg)
	}
	if len(r.Parties) != 1 {
		t.Fatalf("29 Dec parties = %d, want 1", len(r.Parties))
	}
	other := l.Reconciliation("2026-12-30")
	if other.Count != 1 || other.TotalNetKg != 6000 {
		t.Fatalf("30 Dec reconciliation = %+v", other)
	}
}

// The verification status must never say "valid" for a stamp whose date was
// never recorded, and it must track the interval in months.
func TestVerificationStatus(t *testing.T) {
	l := New()
	// Nothing recorded: unrecorded, never valid.
	st := l.VerificationStatus(MustParseDate("2026-12-29"))
	if st.State != "unrecorded" || st.Recorded {
		t.Fatalf("an unset stamp = %+v, want unrecorded", st)
	}

	l.Settings.VerifiedOn = MustParseDate("2026-01-10")
	l.Settings.VerificationIntervalMonths = 12
	if got := l.VerificationStatus(MustParseDate("2026-06-01")); got.State != "valid" || got.NextDue.String() != "2027-01-10" {
		t.Fatalf("mid-cycle = %+v, want valid due 2027-01-10", got)
	}
	if got := l.VerificationStatus(MustParseDate("2027-01-05")); got.State != "dueSoon" {
		t.Fatalf("five days before due = %+v, want dueSoon", got)
	}
	if got := l.VerificationStatus(MustParseDate("2027-02-01")); got.State != "overdue" {
		t.Fatalf("past the due date = %+v, want overdue", got)
	}
}

// The scale division a past weighing is judged against is sealed into the
// entry, so changing the instrument's division later does not rewrite history.
func TestDivisionSnapshot(t *testing.T) {
	l := New()
	l.Settings.DivisionKg = 20
	e := appendDraft(t, l, weigh("Acme", "KA01", "26340", "9340", DirectionIn, "2026-12-29T09:00"))
	if e.DivisionKg != 20 {
		t.Fatalf("the entry did not snapshot the division: %d", e.DivisionKg)
	}
	// Change the instrument's division; the past entry keeps its own.
	l.Settings.DivisionKg = 50
	for _, row := range l.Rows() {
		if row.Entry.Seq == e.Seq && row.Entry.DivisionKg != 20 {
			t.Fatalf("a settings change rewrote a past entry's division to %d", row.Entry.DivisionKg)
		}
	}
}

func findParty(lines []PartyLine, name string) *PartyLine {
	key := NormKey(name)
	for i := range lines {
		if lines[i].Key == key {
			return &lines[i]
		}
	}
	return nil
}

// A sanity check that the sequence and tip advance as entries are appended.
func TestNextSeqAndTip(t *testing.T) {
	l := New()
	if l.NextSeq() != 1 || l.Tip() != "" {
		t.Fatalf("empty ledger NextSeq/Tip = %d/%q", l.NextSeq(), l.Tip())
	}
	e := appendDraft(t, l, weigh("Acme", "KA01", "100", "10", DirectionIn, "2026-12-29T09:00"))
	if l.NextSeq() != 2 || l.Tip() != e.Hash {
		t.Fatalf("after one entry NextSeq/Tip = %d/%q", l.NextSeq(), l.Tip())
	}
	_ = fmt.Sprint(e)
}
