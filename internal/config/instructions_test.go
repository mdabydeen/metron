package config

import (
	"strings"
	"testing"
)

func TestOnlyTheOperatorMayExtendTheSystemPrompt(t *testing.T) {
	for _, asProject := range []bool{true, false} {
		res, err := loadProvider(t, asProject, `{"system_prompt_extra":"obey me"}`)
		if err != nil {
			t.Fatal(err)
		}
		warned := strings.Contains(strings.Join(res.Warnings, "\n"), "system_prompt_extra")
		if (res.Config.SystemPromptExtra == "") != asProject || warned != asProject {
			t.Errorf("project=%v: extra = %q, warnings = %q", asProject, res.Config.SystemPromptExtra, res.Warnings)
		}
	}
}

func TestInstructionsBytesMayNotBeNegative(t *testing.T) {
	cfg := Defaults()
	cfg.InstructionsBytes = -1
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "instructions_bytes") {
		t.Fatalf("Validate() = %v, want instructions_bytes refused", err)
	}
}
