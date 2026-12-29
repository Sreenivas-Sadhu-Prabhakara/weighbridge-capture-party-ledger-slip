package weighbridge

import (
	"fmt"
	"sort"
	"strings"
)

// Entry is one line of the weighbridge log. The log is append-only: an entry is
// never edited and never deleted once it is written. A mistake is fixed by
// writing a NEW entry that supersedes the old one — a correction with its own
// weights, or a plain cancellation — and both the old line and the new one stay
// on the log, visibly marked. A balance is never a stored running total; every
// total this tool shows is worked out by replaying the entries that are still
// in force. That is what lets a correction recorded late give exactly the same
// answer as one recorded in order, and what stops a quiet edit to a past
// weighing passing unseen.
type Entry struct {
	Seq       int    `json:"seq"`
	Party     string `json:"party"`
	Vehicle   string `json:"vehicle"`
	Material  string `json:"material"`
	Direction string `json:"direction"`

	GrossKg int `json:"grossKg"`
	TareKg  int `json:"tareKg"`

	// WeighedAt is the wall-clock time the operator says the weighing happened
	// — what goes on the slip. RecordedAt is when this entry was written to the
	// log, set by the tool and never by a form. The two are different facts and
	// a register has to keep them apart.
	WeighedAt  Stamp  `json:"weighedAt"`
	RecordedAt string `json:"recordedAt"`

	// DivisionKg is the weighbridge's scale interval as it stood when this entry
	// was recorded, snapshotted into the entry. Changing the instrument's
	// division later must not change whether a past reading was on the step, so
	// the figure a past entry is judged against lives inside the entry, sealed
	// by its hash.
	DivisionKg int `json:"divisionKg"`

	// Supersedes is the seq of the entry this one corrects or cancels, 0 for an
	// original weighing. Void marks a plain cancellation with no replacement
	// weight. Reason is required whenever Supersedes is set.
	Supersedes int    `json:"supersedes"`
	Void       bool   `json:"void"`
	Reason     string `json:"reason"`

	Note string `json:"note"`

	Version  string `json:"version"`
	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// NetKg is the billable weight: gross minus tare. A cancellation carries no
// weights and nets zero.
func (e Entry) NetKg() int {
	if e.Void {
		return 0
	}
	return e.GrossKg - e.TareKg
}

// Settings is the weighbridge and its owner — the master data a slip is printed
// against. None of it is interpreted against a past weighing's net (that is
// intrinsic to the entry), so it may be edited; the one figure a past entry
// depends on, the scale division, is snapshotted into each entry instead.
type Settings struct {
	BusinessName string `json:"businessName"`
	Locality     string `json:"locality"`
	Jurisdiction string `json:"jurisdiction"`

	WeighbridgeName string `json:"weighbridgeName"`
	SerialNo        string `json:"serialNo"`
	CapacityKg      int    `json:"capacityKg"`
	DivisionKg      int    `json:"divisionKg"`

	VerifiedOn                 Date   `json:"verifiedOn"`
	VerificationIntervalMonths int    `json:"verificationIntervalMonths"`
	Verifier                   string `json:"verifier"`
	CertNumber                 string `json:"certNumber"`
}

// Ledger is the whole data file: the settings and the append-only log.
type Ledger struct {
	Settings Settings `json:"settings"`
	Entries  []Entry  `json:"entries"`
}

// New starts an empty ledger with the default verification interval.
func New() *Ledger {
	return &Ledger{
		Settings: Settings{
			Jurisdiction:               "OTHER",
			VerificationIntervalMonths: DefaultVerificationIntervalMonths,
		},
		Entries: []Entry{},
	}
}

// Normalise tidies the SETTINGS only. It never touches an entry: an entry is
// sealed by its hash exactly as it was written, and rewriting any field on load
// would break the chain for no reason. A ledger loaded from a hand-edited file
// still has its entries verified by VerifyChain, not silently repaired.
func (l *Ledger) Normalise() {
	s := &l.Settings
	s.BusinessName = clip(s.BusinessName)
	s.Locality = clip(s.Locality)
	s.WeighbridgeName = clip(s.WeighbridgeName)
	s.SerialNo = clip(s.SerialNo)
	s.Verifier = clip(s.Verifier)
	s.CertNumber = clip(s.CertNumber)
	if !validJurisdiction(s.Jurisdiction) {
		s.Jurisdiction = "OTHER"
	}
	if s.VerificationIntervalMonths <= 0 {
		s.VerificationIntervalMonths = DefaultVerificationIntervalMonths
	}
	if s.VerificationIntervalMonths > MaxVerificationIntervalMonths {
		s.VerificationIntervalMonths = MaxVerificationIntervalMonths
	}
	if s.CapacityKg < 0 {
		s.CapacityKg = 0
	}
	if s.CapacityKg > MaxKg {
		s.CapacityKg = MaxKg
	}
	if s.DivisionKg < 0 {
		s.DivisionKg = 0
	}
	if s.DivisionKg > MaxKg {
		s.DivisionKg = MaxKg
	}
	if l.Entries == nil {
		l.Entries = []Entry{}
	}
}

// ValidateSettings refuses settings the owner is trying to save, rather than
// quietly repairing them, so the form tells them what is wrong.
func (s Settings) Validate() error {
	if !validJurisdiction(s.Jurisdiction) {
		return fmt.Errorf("market %q is not one of IN, PH or OTHER", s.Jurisdiction)
	}
	if s.CapacityKg < 0 || s.CapacityKg > MaxKg {
		return fmt.Errorf("a capacity of %d kg is not one this tool takes: use 0 to %d", s.CapacityKg, MaxKg)
	}
	if s.DivisionKg < 0 || s.DivisionKg > MaxKg {
		return fmt.Errorf("a scale division of %d kg is not one this tool takes: use 0 to %d", s.DivisionKg, MaxKg)
	}
	if s.CapacityKg > 0 && s.DivisionKg > s.CapacityKg {
		return fmt.Errorf("the scale division (%d kg) cannot be larger than the capacity (%d kg)", s.DivisionKg, s.CapacityKg)
	}
	if s.VerificationIntervalMonths < 1 || s.VerificationIntervalMonths > MaxVerificationIntervalMonths {
		return fmt.Errorf("a verification interval of %d months is not one this tool takes: use 1 to %d", s.VerificationIntervalMonths, MaxVerificationIntervalMonths)
	}
	if !s.VerifiedOn.Zero() && (s.VerifiedOn.Year < earliestYear || s.VerifiedOn.Year > latestYear) {
		return fmt.Errorf("the verification date %s looks like a typing slip — this tool takes years %d to %d", s.VerifiedOn, earliestYear, latestYear)
	}
	return nil
}

func validJurisdiction(j string) bool {
	switch j {
	case "IN", "PH", "OTHER":
		return true
	}
	return false
}

// Draft is a weighing (or a correction, or a cancellation) the operator is
// trying to record. Weights arrive as the strings that were typed so the tool
// parses them itself — refusing a decimal and reading a thousands grouping —
// rather than trusting a number the form already mangled.
type Draft struct {
	Party     string `json:"party"`
	Vehicle   string `json:"vehicle"`
	Material  string `json:"material"`
	Direction string `json:"direction"`
	Gross     string `json:"gross"`
	Tare      string `json:"tare"`
	WeighedAt string `json:"weighedAt"`
	Note      string `json:"note"`

	Supersedes int    `json:"supersedes"`
	Void       bool   `json:"void"`
	Reason     string `json:"reason"`
}

// Prepare turns a draft into the exact entry that will be appended: validated,
// with its scale division snapshotted from the current settings, its sequence
// and recorded-at set, and its place in the hash chain sealed. It returns the
// non-blocking warnings too (a reading off the scale division, a cancelled
// weighing), so the interface can show them without the entry being refused.
//
// It does not mutate the ledger; the store appends what it returns under a lock.
func (l *Ledger) Prepare(d Draft, nextSeq int, prevHash, recordedAt string) (Entry, []string, error) {
	e := Entry{
		Seq:        nextSeq,
		Party:      clip(d.Party),
		Vehicle:    clip(d.Vehicle),
		Material:   clip(d.Material),
		Direction:  strings.ToLower(strings.TrimSpace(d.Direction)),
		Note:       clip(d.Note),
		Supersedes: d.Supersedes,
		Void:       d.Void,
		Reason:     clip(d.Reason),
		DivisionKg: l.Settings.DivisionKg,
		RecordedAt: recordedAt,
		Version:    EntryVersion,
	}
	if e.Direction == "" {
		e.Direction = DirectionIn
	}
	if e.Direction != DirectionIn && e.Direction != DirectionOut {
		return Entry{}, nil, fmt.Errorf("direction %q is not %q or %q", d.Direction, DirectionIn, DirectionOut)
	}
	if e.Party == "" {
		return Entry{}, nil, fmt.Errorf("the weighing needs a party — who is it for?")
	}
	if e.Vehicle == "" {
		return Entry{}, nil, fmt.Errorf("the weighing needs a vehicle number")
	}

	stamp, err := ParseStamp(d.WeighedAt)
	if err != nil {
		return Entry{}, nil, err
	}
	if y := stamp.Year(); y < earliestYear || y > latestYear {
		return Entry{}, nil, fmt.Errorf("the weighing time %s looks like a typing slip — this tool takes years %d to %d", stamp, earliestYear, latestYear)
	}
	e.WeighedAt = stamp

	// A correction or a cancellation must point at an entry that is still in
	// force, and must give a reason.
	if d.Supersedes != 0 {
		if strings.TrimSpace(e.Reason) == "" {
			return Entry{}, nil, fmt.Errorf("a correction or cancellation needs a reason")
		}
		target, ok := l.find(d.Supersedes)
		if !ok {
			return Entry{}, nil, fmt.Errorf("there is no entry #%d to correct", d.Supersedes)
		}
		if target.Void {
			return Entry{}, nil, fmt.Errorf("entry #%d is itself a cancellation and cannot be corrected", d.Supersedes)
		}
		if by := l.supersededBy()[d.Supersedes]; by != 0 {
			return Entry{}, nil, fmt.Errorf("entry #%d has already been corrected by entry #%d — correct that one instead", d.Supersedes, by)
		}
	} else if e.Void {
		return Entry{}, nil, fmt.Errorf("a cancellation must say which entry it cancels")
	}

	var warnings []string
	if e.Void {
		// A plain cancellation carries no weights.
		e.GrossKg, e.TareKg = 0, 0
		warnings = append(warnings, "This entry cancels a weighing. Its net is removed from every total.")
	} else {
		gross, err := ParseKg(d.Gross)
		if err != nil {
			return Entry{}, nil, fmt.Errorf("gross weight: %w", err)
		}
		tare, err := ParseKg(d.Tare)
		if err != nil {
			return Entry{}, nil, fmt.Errorf("tare weight: %w", err)
		}
		if gross <= tare {
			return Entry{}, nil, fmt.Errorf("the net would be %d kg: the gross (%s kg) must be more than the tare (%s kg) — check the two readings have not been swapped", gross-tare, FormatKg(gross), FormatKg(tare))
		}
		if l.Settings.CapacityKg > 0 && gross > l.Settings.CapacityKg {
			return Entry{}, nil, fmt.Errorf("the gross (%s kg) is over the weighbridge's capacity (%s kg) — check the reading", FormatKg(gross), FormatKg(l.Settings.CapacityKg))
		}
		e.GrossKg, e.TareKg = gross, tare
		if !OnDivision(gross, e.DivisionKg) {
			warnings = append(warnings, fmt.Sprintf("The gross (%s kg) is not a multiple of the %d kg scale division — check the reading was copied correctly.", FormatKg(gross), e.DivisionKg))
		}
		if !OnDivision(tare, e.DivisionKg) {
			warnings = append(warnings, fmt.Sprintf("The tare (%s kg) is not a multiple of the %d kg scale division — check the reading was copied correctly.", FormatKg(tare), e.DivisionKg))
		}
	}

	e.PrevHash = prevHash
	e.Hash = hashOf(prevHash, e)
	return e, warnings, nil
}

func (l *Ledger) find(seq int) (Entry, bool) {
	for _, e := range l.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// supersededBy maps the seq of an entry to the seq of the entry that supersedes
// it. An entry in this map is no longer in force.
func (l *Ledger) supersededBy() map[int]int {
	out := make(map[int]int, len(l.Entries))
	for _, e := range l.Entries {
		if e.Supersedes != 0 {
			if _, already := out[e.Supersedes]; !already {
				out[e.Supersedes] = e.Seq
			}
		}
	}
	return out
}

// effective reports whether an entry still counts: it has not been cancelled
// and nothing later supersedes it.
func isEffective(e Entry, superseded map[int]int) bool {
	return !e.Void && superseded[e.Seq] == 0
}

// EffectiveEntries are the entries still in force — the ones every total is
// replayed from. The result does not depend on the order of l.Entries, because
// supersession is by reference to a seq, not by position.
func (l *Ledger) EffectiveEntries() []Entry {
	superseded := l.supersededBy()
	var out []Entry
	for _, e := range l.Entries {
		if isEffective(e, superseded) {
			out = append(out, e)
		}
	}
	return out
}

// Row is one line of the log board: the entry, its net, and how it stands.
type Row struct {
	Entry           Entry  `json:"entry"`
	NetKg           int    `json:"netKg"`
	Effective       bool   `json:"effective"`
	SupersededBy    int    `json:"supersededBy"`
	Kind            string `json:"kind"` // weighment | correction | cancellation
	GrossOnDivision bool   `json:"grossOnDivision"`
	TareOnDivision  bool   `json:"tareOnDivision"`
}

// Rows is the whole log, newest first, for the board.
func (l *Ledger) Rows() []Row {
	superseded := l.supersededBy()
	rows := make([]Row, 0, len(l.Entries))
	for _, e := range l.Entries {
		kind := "weighment"
		switch {
		case e.Void:
			kind = "cancellation"
		case e.Supersedes != 0:
			kind = "correction"
		}
		rows = append(rows, Row{
			Entry:           e,
			NetKg:           e.NetKg(),
			Effective:       isEffective(e, superseded),
			SupersededBy:    superseded[e.Seq],
			Kind:            kind,
			GrossOnDivision: e.Void || OnDivision(e.GrossKg, e.DivisionKg),
			TareOnDivision:  e.Void || OnDivision(e.TareKg, e.DivisionKg),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Entry.Seq > rows[j].Entry.Seq })
	return rows
}

// PartyLine is one party's standing in the ledger, all of it replayed from the
// entries still in force.
type PartyLine struct {
	Party     string `json:"party"`
	Key       string `json:"key"`
	NetKg     int    `json:"netKg"`
	Count     int    `json:"count"`
	InNetKg   int    `json:"inNetKg"`
	OutNetKg  int    `json:"outNetKg"`
	InCount   int    `json:"inCount"`
	OutCount  int    `json:"outCount"`
	LatestSeq int    `json:"latestSeq"`
}

// PartyLedgerResult is the party-wise ledger and the look-alike names the
// operator should check.
type PartyLedgerResult struct {
	Lines      []PartyLine     `json:"lines"`
	LookAlikes []LookAlikePair `json:"lookAlikes"`
}

// PartyLedger groups the entries still in force by party, folding spellings
// that differ only in case, spacing or punctuation onto one line, and flags the
// names that are merely close as look-alikes for the operator to judge.
func (l *Ledger) PartyLedger() PartyLedgerResult {
	byKey := map[string]*PartyLine{}
	var order []string
	for _, e := range l.EffectiveEntries() {
		key := NormKey(e.Party)
		line := byKey[key]
		if line == nil {
			line = &PartyLine{Party: e.Party, Key: key}
			byKey[key] = line
			order = append(order, key)
		}
		net := e.NetKg()
		line.NetKg += net
		line.Count++
		if e.Direction == DirectionOut {
			line.OutNetKg += net
			line.OutCount++
		} else {
			line.InNetKg += net
			line.InCount++
		}
		if e.Seq >= line.LatestSeq {
			line.LatestSeq = e.Seq
			line.Party = e.Party // the most recent spelling wins for display
		}
	}
	lines := make([]PartyLine, 0, len(order))
	names := make([]string, 0, len(order))
	for _, key := range order {
		lines = append(lines, *byKey[key])
		names = append(names, byKey[key].Party)
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].NetKg != lines[j].NetKg {
			return lines[i].NetKg > lines[j].NetKg
		}
		return strings.ToLower(lines[i].Party) < strings.ToLower(lines[j].Party)
	})
	result := PartyLedgerResult{Lines: lines, LookAlikes: []LookAlikePair{}}
	if len(names) <= 2000 {
		if la := LookAlikes(names); la != nil {
			result.LookAlikes = la
		}
	}
	return result
}

// DailyReconciliation is one day's weighments reconciled: the totals a
// supervisor checks the day's paper slips against.
type DailyReconciliation struct {
	Day         string      `json:"day"`
	TotalNetKg  int         `json:"totalNetKg"`
	Count       int         `json:"count"`
	InNetKg     int         `json:"inNetKg"`
	OutNetKg    int         `json:"outNetKg"`
	InCount     int         `json:"inCount"`
	OutCount    int         `json:"outCount"`
	Parties     []PartyLine `json:"parties"`
	Corrections int         `json:"corrections"`
}

// Reconciliation totals one calendar day. Corrections counts the cancellations
// and corrections whose own weighing time falls on the day, so a total that
// does not match the paper has a visible reason rather than a silent one.
func (l *Ledger) Reconciliation(day string) DailyReconciliation {
	out := DailyReconciliation{Day: day, Parties: []PartyLine{}}
	byKey := map[string]*PartyLine{}
	var order []string
	for _, e := range l.EffectiveEntries() {
		if e.WeighedAt.Day() != day {
			continue
		}
		net := e.NetKg()
		out.TotalNetKg += net
		out.Count++
		key := NormKey(e.Party)
		line := byKey[key]
		if line == nil {
			line = &PartyLine{Party: e.Party, Key: key}
			byKey[key] = line
			order = append(order, key)
		}
		line.NetKg += net
		line.Count++
		if e.Direction == DirectionOut {
			out.OutNetKg += net
			out.OutCount++
			line.OutNetKg += net
			line.OutCount++
		} else {
			out.InNetKg += net
			out.InCount++
			line.InNetKg += net
			line.InCount++
		}
		if e.Seq >= line.LatestSeq {
			line.LatestSeq = e.Seq
			line.Party = e.Party
		}
	}
	for _, e := range l.Entries {
		if e.Supersedes != 0 && e.WeighedAt.Day() == day {
			out.Corrections++
		}
	}
	for _, key := range order {
		out.Parties = append(out.Parties, *byKey[key])
	}
	sort.SliceStable(out.Parties, func(i, j int) bool {
		if out.Parties[i].NetKg != out.Parties[j].NetKg {
			return out.Parties[i].NetKg > out.Parties[j].NetKg
		}
		return strings.ToLower(out.Parties[i].Party) < strings.ToLower(out.Parties[j].Party)
	})
	return out
}

// VerificationStatus is where the weighbridge's Legal Metrology stamp stands on
// a given day. A stamp whose date was never recorded is reported as exactly
// that — never as "valid" — because the most dangerous answer this tool could
// give is a reassuring one it has no basis for.
type VerificationStatus struct {
	Recorded       bool   `json:"recorded"`
	VerifiedOn     Date   `json:"verifiedOn"`
	IntervalMonths int    `json:"intervalMonths"`
	NextDue        Date   `json:"nextDue"`
	State          string `json:"state"` // unrecorded | valid | dueSoon | overdue
	DaysLeft       int    `json:"daysLeft"`
	AsOf           Date   `json:"asOf"`
	Note           string `json:"note"`
}

// VerificationStatus works the stamp's standing out for the day asked about.
func (l *Ledger) VerificationStatus(asOf Date) VerificationStatus {
	s := l.Settings
	out := VerificationStatus{
		IntervalMonths: s.VerificationIntervalMonths,
		AsOf:           asOf,
	}
	if out.IntervalMonths <= 0 {
		out.IntervalMonths = DefaultVerificationIntervalMonths
	}
	if s.VerifiedOn.Zero() {
		out.State = "unrecorded"
		out.Note = "No verification date has been recorded, so this tool cannot say the weighbridge is verified. Record the date on the stamping certificate under the weighbridge settings."
		return out
	}
	out.Recorded = true
	out.VerifiedOn = s.VerifiedOn
	out.NextDue = AddMonths(s.VerifiedOn, out.IntervalMonths)
	out.DaysLeft = DaysBetween(asOf, out.NextDue)
	switch {
	case asOf.After(out.NextDue):
		out.State = "overdue"
		out.Note = fmt.Sprintf("Reverification was due by %s, %d day(s) ago. Weighing for trade on a lapsed stamp is an offence under the Legal Metrology Act.", out.NextDue, -out.DaysLeft)
	case out.DaysLeft <= VerificationDueSoonDays:
		out.State = "dueSoon"
		out.Note = fmt.Sprintf("Reverification is due by %s, in %d day(s). Arrange the inspection and the test weights.", out.NextDue, out.DaysLeft)
	default:
		out.State = "valid"
		out.Note = fmt.Sprintf("Verified on %s; reverification due by %s on a %d-month interval. Confirm the interval against the current rules.", out.VerifiedOn, out.NextDue, out.IntervalMonths)
	}
	return out
}

// NextSeq is the sequence number the next appended entry will take.
func (l *Ledger) NextSeq() int {
	max := 0
	for _, e := range l.Entries {
		if e.Seq > max {
			max = e.Seq
		}
	}
	return max + 1
}

// Tip is the hash of the last entry, the one the next entry links to.
func (l *Ledger) Tip() string {
	if len(l.Entries) == 0 {
		return ""
	}
	return l.Entries[len(l.Entries)-1].Hash
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > MaxTextLen {
		return string(r[:MaxTextLen])
	}
	return string(r)
}
