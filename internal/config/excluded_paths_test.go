package config

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestProjectCannotChangeExcludedPaths(t *testing.T) {
	isolate(t)
	if err := os.WriteFile(ProjectFile, []byte(`{"excluded_paths":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !slices.Equal(res.Config.ExcludedPaths, Defaults().ExcludedPaths) {
		t.Fatalf("ExcludedPaths = %v, want the defaults kept", res.Config.ExcludedPaths)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "excluded_paths; ignored") {
		t.Fatalf("warnings = %v, want the refusal announced", res.Warnings)
	}
}

func TestValidateRejectsAnUnusableExclusion(t *testing.T) {
	cfg := Defaults()
	cfg.ExcludedPaths = []string{"../outside"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "parent traversal") {
		t.Fatalf("Validate() error = %v, want the pattern rejected", err)
	}
}
