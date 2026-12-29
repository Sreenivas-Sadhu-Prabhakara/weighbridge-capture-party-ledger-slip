package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/weighbridge-capture-party-ledger-slip/internal/weighbridge"
)

// An empty data file is a truncated one, not a new log. Opening it as new would
// silently lose every weighing it held, so it is refused.
func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new log")
	}
}

func TestCorruptDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file opened without complaint")
	}
}

// A failed save must change neither disk nor memory.
func TestFailedSaveChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "log.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Append(weighbridge.Draft{Party: "Acme", Vehicle: "KA01",
		Gross: "20000", Tare: "5000", Direction: "in", WeighedAt: "2026-12-29T09:00"}); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) { s.Read(func(l *weighbridge.Ledger) { n = len(l.Entries) }); return }
	if count() != 1 {
		t.Fatalf("after one append the log holds %d", count())
	}

	// Make the directory a file so every save fails.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Append(weighbridge.Draft{Party: "Zenith", Vehicle: "KA02",
		Gross: "12000", Tare: "4000", Direction: "in", WeighedAt: "2026-12-29T10:00"}); err == nil {
		t.Fatal("an append that could not be saved reported success")
	}
	if count() != 1 {
		t.Fatalf("a failed append left %d entries in memory, want 1", count())
	}
}

// A reopened log holds what was written, and its hash chain still verifies —
// the data really lands on disk.
func TestAppendSurvivesReopenAndVerifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, _, err := s.Append(weighbridge.Draft{Party: "Acme", Vehicle: "KA01",
			Gross: "20000", Tare: "5000", Direction: "in", WeighedAt: "2026-12-29T09:00"}); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	reopened.Read(func(l *weighbridge.Ledger) {
		if len(l.Entries) != 3 {
			t.Fatalf("reopened log holds %d entries, want 3", len(l.Entries))
		}
		if v := weighbridge.VerifyChain(l.Entries); !v.OK {
			t.Fatalf("the reopened chain does not verify: %+v", v)
		}
	})
}
