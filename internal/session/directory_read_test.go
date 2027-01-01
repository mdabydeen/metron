package session

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type interruptedDirectory struct {
	entries []os.DirEntry
	failed  bool
}

func (d *interruptedDirectory) ReadDir(n int) ([]os.DirEntry, error) {
	if d.failed {
		return nil, io.ErrUnexpectedEOF
	}
	d.failed = true
	return d.entries, nil
}

func TestDirectoryReadFailureDiscardsAPartialList(t *testing.T) {
	dir := t.TempDir()
	id := NewID(time.Now())
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := readSessionEntries(&interruptedDirectory{entries: entries})
	if !errors.Is(err, io.ErrUnexpectedEOF) || sessions != nil {
		t.Fatalf("partial sessions accepted: %v %v", sessions, err)
	}
}

func TestListRefusesAnEndlessDirectory(t *testing.T) {
	entries := make([]os.DirEntry, 10001)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	one, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range entries {
		entries[i] = one[0]
	}
	if _, err := readSessionEntries(&interruptedDirectory{entries: entries}); err == nil || errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("readSessionEntries() = %v, want the entry limit enforced", err)
	}
}

func TestPruneUsesTheConfiguredAge(t *testing.T) {
	s := store(t)
	s.MaxAge = time.Hour
	id := "20260101-000001"
	if err := s.Save(meta(id), nil); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(s.Path(id), old, old); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Prune(); n != 1 || err != nil {
		t.Fatalf("Prune() = %d, %v, want the expired session removed", n, err)
	}
}
