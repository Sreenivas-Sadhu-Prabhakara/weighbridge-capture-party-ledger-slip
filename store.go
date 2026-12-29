package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/weighbridge-capture-party-ledger-slip/internal/weighbridge"
)

// Store keeps the weighbridge log in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the owner points
// -data at. Writes go to a temporary file in the same directory and are then
// renamed over the old one, so a crash, a full disk or a pulled plug leaves the
// previous good file intact rather than half of a new one — and memory is only
// changed once the save has succeeded.
type Store struct {
	mu     sync.RWMutex
	path   string
	ledger *weighbridge.Ledger
}

// OpenStore loads the data file, or starts an empty log if there is not one
// yet. It does not create the file until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, ledger: weighbridge.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		// An empty file is a cut-off one, not a new log. Opening it as new
		// would hide the loss of every weighing it held.
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new log", absolute)
	}
	loaded := weighbridge.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON — it may be truncated or corrupt: restore your backup copy rather than letting the tool start empty: %w", absolute, err)
	}
	loaded.Normalise()
	s.ledger = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the ledger under a read lock.
func (s *Store) Read(fn func(l *weighbridge.Ledger)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.ledger)
}

// Append validates a draft against the current ledger, seals it into the hash
// chain and writes it. The log only ever grows: there is no path to edit or
// remove an entry. It returns the saved entry and any non-blocking warnings.
func (s *Store) Append(d weighbridge.Draft) (weighbridge.Entry, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.ledger.Entries) >= weighbridge.MaxEntries {
		return weighbridge.Entry{}, nil, fmt.Errorf("this log already holds %d entries, the most this tool keeps", weighbridge.MaxEntries)
	}

	entry, warnings, err := s.ledger.Prepare(d, s.ledger.NextSeq(), s.ledger.Tip(), time.Now().Format(time.RFC3339))
	if err != nil {
		return weighbridge.Entry{}, nil, err
	}

	next := &weighbridge.Ledger{Settings: s.ledger.Settings}
	next.Entries = make([]weighbridge.Entry, len(s.ledger.Entries), len(s.ledger.Entries)+1)
	copy(next.Entries, s.ledger.Entries)
	next.Entries = append(next.Entries, entry)

	if err := s.save(next); err != nil {
		return weighbridge.Entry{}, nil, err
	}
	s.ledger = next
	return entry, warnings, nil
}

// UpdateSettings replaces the weighbridge master data. It never touches the
// entries, so a change to the scale division or the verification date leaves
// every sealed weighing exactly as it was.
func (s *Store) UpdateSettings(in weighbridge.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := in.Validate(); err != nil {
		return err
	}
	next := &weighbridge.Ledger{Settings: in}
	next.Entries = make([]weighbridge.Entry, len(s.ledger.Entries))
	copy(next.Entries, s.ledger.Entries)
	next.Normalise()
	if err := s.save(next); err != nil {
		return err
	}
	s.ledger = next
	return nil
}

// save writes the data file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func (s *Store) save(ledger *weighbridge.Ledger) error {
	raw, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the log: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The log holds a business's own weighments. It is readable by its owner
	// and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
