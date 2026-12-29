package weighbridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Two kinds of time live in this tool, and they are kept apart on purpose.
//
//   - A Date is a calendar day with no clock and no zone — the day printed on a
//     verification certificate, "verified until", the day a daily
//     reconciliation is drawn for. Comparing days parsed in different zones is
//     the classic way to be a day out, so a Date carries only three numbers.
//   - A Stamp is a wall-clock reading, "2026-12-29T14:30", the time written on a
//     weighbridge slip. It is what the operator asserts the weighing happened
//     at. It is recorded separately from the moment the entry was saved (see
//     Entry.RecordedAt), because the two are different facts and a register has
//     to show both.

const isoDay = "2006-01-02"

// Date is a calendar day.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

func fromTime(t time.Time) Date { return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()} }

// NewDate builds a day, normalising overflow the way time.Date does.
func NewDate(y int, m time.Month, d int) Date {
	return fromTime(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

func (d Date) t() time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

// Zero reports a day that was never set — "not recorded", a meaningful state:
// a verification date nobody typed in must never read as a current one.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.t().Format(isoDay)
}

func (d Date) Before(o Date) bool { return d.t().Before(o.t()) }
func (d Date) After(o Date) bool  { return d.t().After(o.t()) }

// ParseDate reads YYYY-MM-DD and refuses a day that does not exist in its
// month, so 2026-02-30 is an error rather than quietly becoming March. An empty
// string is the zero date, because "not recorded" is a legitimate answer.
func ParseDate(raw string) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(isoDay, s, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	if t.Format(isoDay) != s {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustParseDate is for tests and literals, where a bad date is a bug.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	*d = Date{Year: shape.Year, Month: shape.Month, Day: shape.Day}
	return nil
}

// Today is the day on this machine, in this machine's own zone. The operator's
// local day is the one that matters for a certificate deadline.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// AddMonths moves a date by whole months, clamping to the end of a shorter
// target month rather than overflowing into the next one. 31 January plus one
// month is 28 (or 29) February, not 3 March.
func AddMonths(d Date, months int) Date {
	if d.Zero() {
		return d
	}
	year := d.Year
	month := int(d.Month) + months
	year += (month - 1) / 12
	month = (month - 1) % 12
	if month < 0 {
		month += 12
		year--
	}
	month++
	day := d.Day
	if last := daysInMonth(year, time.Month(month)); day > last {
		day = last
	}
	return Date{Year: year, Month: time.Month(month), Day: day}
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// DaysBetween counts whole days from a to b, negative when b is earlier.
func DaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() {
		return 0
	}
	return int(b.t().Sub(a.t()).Hours() / 24)
}

// ---------- the wall-clock stamp on a slip ----------

const (
	stampMinute = "2006-01-02T15:04"
	stampSecond = "2006-01-02T15:04:05"
)

// Stamp is a wall-clock reading "YYYY-MM-DDTHH:MM". It is stored as the string
// the operator saw, not as an instant, because a weighbridge slip shows a wall
// clock and attaching a zone to it would only invite a day to shift under it.
type Stamp string

// ParseStamp validates what an <input type="datetime-local"> sends, accepting
// seconds if they are present and dropping them to the minute.
func ParseStamp(raw string) (Stamp, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("enter the date and time of the weighing")
	}
	for _, layout := range []string{stampMinute, stampSecond} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return Stamp(t.Format(stampMinute)), nil
		}
	}
	return "", fmt.Errorf("%q is not a date and time in YYYY-MM-DDTHH:MM form", raw)
}

// NowStamp is the current local wall-clock minute, taken at the moment it is
// called — so a form left open overnight does not offer yesterday.
func NowStamp() Stamp { return Stamp(time.Now().Format(stampMinute)) }

// Day is the calendar day the stamp falls on, used to group a reconciliation.
func (s Stamp) Day() string {
	str := string(s)
	if len(str) < 10 {
		return str
	}
	return str[:10]
}

// Year is the calendar year, used only to catch a slipped digit.
func (s Stamp) Year() int {
	var y int
	if len(s) >= 4 {
		fmt.Sscanf(string(s[:4]), "%d", &y)
	}
	return y
}

func (s Stamp) String() string { return string(s) }
