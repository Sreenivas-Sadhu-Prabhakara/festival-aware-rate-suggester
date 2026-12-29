package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/festival-aware-rate-suggester/internal/festival"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")

	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Nothing saved yet: the file must not exist.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the data file was created before anything was saved")
	}

	if err := store.Write(func(c *festival.Calendar) error {
		c.Settings.BaseRate = 200000
		_, err := c.Put(festival.Event{Name: "Fiesta", Kind: festival.KindFestival, Start: festival.MustParseDate("2027-01-15"), End: festival.MustParseDate("2027-01-17"), UpliftPct: 50})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Re-open and check it survived.
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(c *festival.Calendar) {
		if c.Settings.BaseRate != 200000 {
			t.Errorf("base rate = %d, want 200000", c.Settings.BaseRate)
		}
		if len(c.Events) != 1 {
			t.Fatalf("events = %d, want 1", len(c.Events))
		}
	})
}

// A cut-off or truncated data file must be refused, not opened as empty, so a
// lost calendar is loud rather than silent.
func TestStoreRefusesEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("an empty data file should be refused")
	}
}

func TestStoreRefusesBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("a broken data file should be refused")
	}
}

// A failed write must leave the previous good file intact.
func TestWriteFailureKeepsOldData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(c *festival.Calendar) error { c.Settings.BaseRate = 100000; return nil }); err != nil {
		t.Fatal(err)
	}
	// This write errors inside fn; the base rate must stay what it was.
	wantErr := store.Write(func(c *festival.Calendar) error {
		c.Settings.BaseRate = 999999
		return os.ErrInvalid
	})
	if wantErr == nil {
		t.Fatal("expected the write to fail")
	}
	store.Read(func(c *festival.Calendar) {
		if c.Settings.BaseRate != 100000 {
			t.Errorf("base rate = %d after a failed write, want 100000", c.Settings.BaseRate)
		}
	})
}
