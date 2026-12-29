package weighbridge

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// The log is tamper-evident, and the words are used here because the thing is
// actually built. Each entry stores the hash of the entry before it together
// with a hash of its own content; changing any saved field, or cutting an entry
// out of the middle, leaves a hash that no longer matches, and Verify re-walks
// the whole chain and names the first entry where it breaks.
//
// This does not stop someone with the file from rewriting the whole chain from
// a chosen point — nothing on one machine can. It makes a quiet edit to one
// weighment show up, which is the property a weight register actually needs.

// EntryVersion tags the canonical form an entry's hash is taken over. It is
// part of the hashed content, so a later version that adds a field hashes under
// its own tag and every entry already written still verifies under the tag it
// was written with. Never change what v1 means.
const EntryVersion = "weighment-v1"

const (
	fieldSep  = "\x1f"
	recordSep = "\x1e"
)

// canonical is the exact byte string an entry's hash is taken over. The field
// order is fixed for a given version and must never be reordered or have a
// field removed: doing so would make every entry already on disk verify as
// broken.
func (e Entry) canonical() string {
	switch e.Version {
	case EntryVersion, "":
		fields := []string{
			strconv.Itoa(e.Seq),
			e.Party,
			e.Vehicle,
			e.Material,
			e.Direction,
			strconv.Itoa(e.GrossKg),
			strconv.Itoa(e.TareKg),
			string(e.WeighedAt),
			e.RecordedAt,
			strconv.Itoa(e.DivisionKg),
			strconv.Itoa(e.Supersedes),
			boolField(e.Void),
			e.Reason,
			e.Note,
		}
		return EntryVersion + recordSep + strings.Join(fields, fieldSep)
	default:
		// An entry written by a version this build does not know: hash its
		// declared version plus its whole content, so a tampered unknown entry
		// still fails to verify rather than silently passing.
		fields := []string{
			strconv.Itoa(e.Seq), e.Party, e.Vehicle, e.Material, e.Direction,
			strconv.Itoa(e.GrossKg), strconv.Itoa(e.TareKg), string(e.WeighedAt),
			e.RecordedAt, strconv.Itoa(e.DivisionKg), strconv.Itoa(e.Supersedes),
			boolField(e.Void), e.Reason, e.Note,
		}
		return e.Version + recordSep + strings.Join(fields, fieldSep)
	}
}

func boolField(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// hashOf is the stored hash of an entry: the hash of the previous entry's hash
// followed by this entry's canonical content.
func hashOf(prevHash string, e Entry) string {
	sum := sha256.Sum256([]byte(prevHash + recordSep + e.canonical()))
	return hex.EncodeToString(sum[:])
}

// ChainVerdict is the result of re-walking the whole chain.
type ChainVerdict struct {
	OK       bool   `json:"ok"`
	Count    int    `json:"count"`
	BrokenAt int    `json:"brokenAt"` // the seq of the first bad entry, 0 if none
	Detail   string `json:"detail"`
}

// VerifyChain re-walks entries in order and reports the first entry whose stored
// hash does not match its content, or whose link to the entry before it is
// wrong. Entries must be in the order they were appended (by Seq).
func VerifyChain(entries []Entry) ChainVerdict {
	prev := ""
	for i, e := range entries {
		if e.PrevHash != prev {
			return ChainVerdict{
				Count:    len(entries),
				BrokenAt: e.Seq,
				Detail:   "the link into entry #" + strconv.Itoa(e.Seq) + " does not match the entry before it: an entry may have been inserted, removed or reordered",
			}
		}
		want := hashOf(prev, e)
		if e.Hash != want {
			return ChainVerdict{
				Count:    len(entries),
				BrokenAt: e.Seq,
				Detail:   "entry #" + strconv.Itoa(e.Seq) + " (position " + strconv.Itoa(i+1) + ") has been changed since it was recorded: its contents no longer match its seal",
			}
		}
		prev = e.Hash
	}
	return ChainVerdict{OK: true, Count: len(entries), Detail: "every entry's seal matches its contents and the chain is unbroken"}
}
