package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/festival-aware-rate-suggester/internal/festival"
)

// Store keeps the owner's calendar in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever -data points, so
// it can live in a backed-up folder or on a pen drive. Writes go to a temporary
// file in the same directory and are renamed over the old one, so a crash or a
// full disk leaves the previous good file intact rather than half of a new one.
type Store struct {
	mu       sync.RWMutex
	path     string
	calendar *festival.Calendar
}

// OpenStore loads the data file, or starts an empty calendar if there is not
// one yet. It does not create the file until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, calendar: festival.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		// An empty file is a cut-off one, not a new calendar. Opening it as new
		// would hide the loss of every event in it.
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new calendar", absolute)
	}
	loaded := festival.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.calendar = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the calendar under a read lock.
func (s *Store) Read(fn func(c *festival.Calendar)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.calendar)
}

// Write runs fn against a copy of the calendar under a write lock, saves the
// copy, and only then makes it the calendar. If fn or the save fails, memory
// and disk both still hold what they held before.
func (s *Store) Write(fn func(c *festival.Calendar) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.copy()
	if err != nil {
		return err
	}
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.calendar = next
	return nil
}

// Replace swaps the whole event list, keeping the owner's settings, used by an
// import that replaces rather than merges.
func (s *Store) Replace(events []festival.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.copy()
	if err != nil {
		return err
	}
	next.Events = events
	next.Normalise()
	if err := s.save(next); err != nil {
		return err
	}
	s.calendar = next
	return nil
}

func (s *Store) copy() (*festival.Calendar, error) {
	raw, err := json.Marshal(s.calendar)
	if err != nil {
		return nil, fmt.Errorf("could not copy the calendar: %w", err)
	}
	next := festival.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, fmt.Errorf("could not copy the calendar: %w", err)
	}
	next.Normalise()
	return next, nil
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save(calendar *festival.Calendar) error {
	raw, err := json.MarshalIndent(calendar, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the calendar: %w", err)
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
