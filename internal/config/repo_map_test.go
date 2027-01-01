package config

import (
	"strings"
	"testing"
)

func TestValidateRejectsANegativeRepoMapBudget(t *testing.T) {
	cfg := Defaults()
	cfg.RepoMapTokens = -1
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "repo_map_tokens") {
		t.Fatalf("Validate() = %v, want repo_map_tokens rejected", err)
	}
}

func TestTheRepoMapIsOffByDefaultAndZeroIsValid(t *testing.T) {
	cfg := Defaults()
	if cfg.RepoMapTokens != 0 {
		t.Fatalf("RepoMapTokens = %d, want 0", cfg.RepoMapTokens)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}
