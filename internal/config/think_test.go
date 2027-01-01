package config

import (
	"strings"
	"testing"
)

func TestThinkSettingMapsConfiguredValues(t *testing.T) {
	cases := map[string]any{"": nil, "off": false, "ON": true, " high ": "high", "xhigh": "xhigh"}
	for in, want := range cases {
		got, err := ThinkSetting(in)
		if err != nil {
			t.Fatalf("ThinkSetting(%q) error = %v", in, err)
		}
		if got != want {
			t.Errorf("ThinkSetting(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidateRejectsUnknownThinkValues(t *testing.T) {
	cfg := Defaults()
	cfg.Think = "maybe"
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "think must be") {
		t.Fatalf("Validate() error = %v, want a think complaint", err)
	}
}
