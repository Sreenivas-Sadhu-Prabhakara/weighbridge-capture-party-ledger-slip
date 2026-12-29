package weighbridge

// Every figure this tool ships lives here, labelled with where it came from and
// when, and every one that a rule sets is overridable inside the tool. A
// weighbridge's scale interval, its capacity and the cycle its stamp runs on
// are properties of the instrument and of the current rules, and both drift —
// so the tool starts them at a stated default and then follows the figure the
// owner records off their own certificate.

// DefaultVerificationIntervalMonths is how long a weighbridge's Legal Metrology
// stamp is taken to last before reverification is due.
//
// law_check (verified 22 December 2026): the Legal Metrology (General) Rules
// 2011, rule 27(2), as amended by G.S.R. 905(E) of 18 December 2025 (Seventh
// Amendment), set reverification at 24 months for a named list (weights,
// capacity and length measures, tapes, beam scales, counter machines, and
// petrol and diesel dispensers), 60 months for storage tanks, and 12 months
// for everything else. An electronic weighbridge is not on the 24-month list,
// so this tool reads it as the 12-month default — and an instrument must be
// reverified after any repair or reinstallation regardless of the clock.
//
// This is the one figure in the tool that is a legal interval rather than a
// property of the machine, so the interface shows it as "check current rules"
// and lets the owner set the months and the exact date from the certificate.
//
// Source: Legal Metrology (General) Seventh Amendment Rules, 2025 (G.S.R.
// 905(E), 18 December 2025); corroborated by ssrana.in's note on verification
// of weights and measures. See the README rules table for the URLs.
const DefaultVerificationIntervalMonths = 12

// MaxVerificationIntervalMonths caps the interval so a slipped figure cannot
// push a due date a century out. Sixty months is the longest interval the 2025
// amendment names (storage tanks); this tool allows up to ten years to be safe.
const MaxVerificationIntervalMonths = 120

// VerificationDueSoonDays is how far ahead of the due date the status turns to
// "due soon". It is this tool's own convention, not a rule — a reverification
// of a weighbridge needs standard test weights and an inspector's visit to be
// arranged, so a month's notice is a sensible default and the owner can ignore
// it.
const VerificationDueSoonDays = 30

const (
	// MaxTextLen caps every free-text field, so a pasted document cannot bloat
	// the log file.
	MaxTextLen = 300
	// MaxEntries caps the log. A busy weighbridge books a few hundred
	// weighments a day; this holds years of them and stops a runaway writer
	// filling the disk.
	MaxEntries = 500_000
	// earliestYear and latestYear bound a typed date, so a slipped digit shows
	// up as a refusal, not as a weighing in the year 226.
	earliestYear = 2000
	latestYear   = 2100
)

// Directions a weighment can carry. The direction is a label for the ledger —
// material coming in, or a load going out — and it never changes the net, which
// is always gross minus tare.
const (
	DirectionIn  = "in"
	DirectionOut = "out"
)
