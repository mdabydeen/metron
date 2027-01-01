package config

import (
	"strings"
	"testing"
)

func TestMaxRepeatedCallsIsValidated(t *testing.T) {
	for value, ok := range map[int]bool{-1: false, 0: true, 1: false, 2: true} {
		cfg := Defaults()
		cfg.MaxRepeatedCalls = value
		if err := cfg.Validate(); (err == nil) != ok || err != nil && !strings.Contains(err.Error(), "max_repeated_calls") {
			t.Errorf("Validate() with %d = %v", value, err)
		}
	}
}
