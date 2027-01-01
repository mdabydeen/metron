package session

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestInputsAreRecordedAndCleared(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if got, err := s.Inputs(); got != nil || err != nil {
		t.Fatalf("Inputs() = %q, %v before any", got, err)
	}
	for i := range maxInputs + 1 {
		if err := s.RecordInput(fmt.Sprintf("line\n%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Inputs()
	if err != nil || len(got) != maxInputs || got[0] != "line\n1" {
		t.Fatalf("%d inputs, %v, want the latest %d", len(got), err, maxInputs)
	}
	path := filepath.Join(s.Root, Dir, "sessions", inputFile)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("history file = %v, %v, want it private", info, err)
	}
	if err := s.ClearInputs(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Inputs(); len(got) != 0 {
		t.Errorf("%d inputs left after clearing", len(got))
	}
}

func TestInputsMustBeARegularFile(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(s.Root, Dir, "sessions", inputFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Inputs(); err == nil {
		t.Error("want a directory refused")
	}
}
