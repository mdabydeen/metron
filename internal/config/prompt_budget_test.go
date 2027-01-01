package config

import (
	"strings"
	"testing"
)

func TestValidateRejectsANegativePromptBudget(t *testing.T) {
	cfg := Defaults()
	cfg.MaxPromptTokens = -1
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "max_prompt_tokens") {
		t.Fatalf("Validate() = %v, want max_prompt_tokens rejected", err)
	}
}
