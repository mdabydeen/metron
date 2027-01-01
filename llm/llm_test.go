package llm

import (
	"testing"
	"time"
)

func TestUsageAddAccumulates(t *testing.T) {
	u := Usage{PromptTokens: 10, GenTokens: 2}
	u.Add(Usage{PromptTokens: 5, GenTokens: 3})

	if (u != Usage{PromptTokens: 15, GenTokens: 5}) {
		t.Fatalf("Usage = %+v, want the counts summed", u)
	}
}

func TestDefaultOptionsMatchTheDocumentedDefaults(t *testing.T) {
	want := Options{Temperature: 0.1, TopP: 0.95, NumCtx: 16384, MaxOutputTokens: 4096, Timeout: 180 * time.Second}
	if got := DefaultOptions(); got != want {
		t.Fatalf("DefaultOptions() = %+v, want %+v", got, want)
	}
}

func TestSupportsMatchesOnlyAdvertisedCapabilities(t *testing.T) {
	info := ModelInfo{Capabilities: []string{"tools"}}
	if !info.Supports("tools") || info.Supports("thinking") {
		t.Fatalf("Supports() on %v, want tools only", info.Capabilities)
	}
}
