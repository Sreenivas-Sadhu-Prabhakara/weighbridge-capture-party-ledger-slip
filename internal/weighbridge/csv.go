package weighbridge

import (
	"encoding/csv"
	"io"
	"strconv"
)

// The log and a day's reconciliation export as CSV for a spreadsheet. Export
// only: there is no import, because the log is append-only and tamper-evident,
// and letting a file of rows become history would defeat both. A weighing is
// recorded through the form, where it is validated and sealed into the chain.

// WriteLedgerCSV writes the whole log — every entry, in force or not, with its
// standing shown — so an export is a faithful copy and not a flattering one.
func WriteLedgerCSV(w io.Writer, l *Ledger) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{
		"seq", "weighedAt", "recordedAt", "party", "vehicle", "material", "direction",
		"grossKg", "tareKg", "netKg", "standing", "kind", "supersedes", "reason", "note", "divisionKg", "hash",
	}); err != nil {
		return err
	}
	for _, row := range l.Rows() {
		e := row.Entry
		standing := "in force"
		if row.SupersededBy != 0 {
			standing = "superseded by #" + strconv.Itoa(row.SupersededBy)
		} else if e.Void {
			standing = "cancellation"
		}
		rec := []string{
			strconv.Itoa(e.Seq), e.WeighedAt.String(), e.RecordedAt, e.Party, e.Vehicle, e.Material, e.Direction,
			strconv.Itoa(e.GrossKg), strconv.Itoa(e.TareKg), strconv.Itoa(row.NetKg), standing, row.Kind,
			zeroBlank(e.Supersedes), e.Reason, e.Note, strconv.Itoa(e.DivisionKg), e.Hash,
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteReconciliationCSV writes one day's party-wise totals, with a totals row.
func WriteReconciliationCSV(w io.Writer, r DailyReconciliation) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"day", "party", "inNetKg", "outNetKg", "netKg", "weighments"}); err != nil {
		return err
	}
	for _, p := range r.Parties {
		if err := cw.Write([]string{
			r.Day, p.Party, strconv.Itoa(p.InNetKg), strconv.Itoa(p.OutNetKg), strconv.Itoa(p.NetKg), strconv.Itoa(p.Count),
		}); err != nil {
			return err
		}
	}
	if err := cw.Write([]string{
		r.Day, "ALL PARTIES", strconv.Itoa(r.InNetKg), strconv.Itoa(r.OutNetKg), strconv.Itoa(r.TotalNetKg), strconv.Itoa(r.Count),
	}); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

func zeroBlank(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}
