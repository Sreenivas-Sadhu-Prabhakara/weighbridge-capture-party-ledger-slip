package weighbridge

import (
	"strings"
	"testing"
)

func TestWriteLedgerCSVHoldsEveryEntryWithStanding(t *testing.T) {
	l := New()
	orig := appendDraft(t, l, weigh("Acme Steels", "KA01AB1234", "26340", "9340", DirectionIn, "2026-12-29T09:00"))
	appendDraft(t, l, Draft{Party: "Acme Steels", Vehicle: "KA01AB1234", Direction: DirectionIn,
		Gross: "27340", Tare: "9340", WeighedAt: "2026-12-29T09:00", Supersedes: orig.Seq, Reason: "re-read"})

	var b strings.Builder
	if err := WriteLedgerCSV(&b, l); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"seq,weighedAt", "Acme Steels", "superseded by #", "17000", "18000", "correction"} {
		if !strings.Contains(out, want) {
			t.Errorf("the ledger CSV is missing %q:\n%s", want, out)
		}
	}
}

func TestWriteReconciliationCSVHasTotalsRow(t *testing.T) {
	l := New()
	appendDraft(t, l, weigh("Acme", "KA01", "20000", "5000", DirectionIn, "2026-12-29T09:00"))
	appendDraft(t, l, weigh("Zenith", "KA02", "12000", "4000", DirectionIn, "2026-12-29T10:00"))
	var b strings.Builder
	if err := WriteReconciliationCSV(&b, l.Reconciliation("2026-12-29")); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "ALL PARTIES") || !strings.Contains(out, "23000") {
		t.Errorf("the reconciliation CSV has no totals row:\n%s", out)
	}
}
