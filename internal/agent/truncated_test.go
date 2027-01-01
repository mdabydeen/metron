package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/mdabydeen/metron/internal/ollama"
)

// truncatedChatter always stops at the output budget with nothing to show.
type truncatedChatter struct{}

func (truncatedChatter) Chat(context.Context, []ollama.Message, []ollama.Tool) (*ollama.Reply, error) {
	return &ollama.Reply{Message: ollama.Message{Role: "assistant"}, Truncated: true}, nil
}

func TestStepReportsATruncatedReplyInsteadOfAnEmptyAnswer(t *testing.T) {
	a := New(truncatedChatter{}, DefaultOptions())

	got, err := a.Step(context.Background(), "hi")
	if !errors.Is(err, errTruncated) {
		t.Fatalf("Step() error = %v, want errTruncated", err)
	}
	if got != "" {
		t.Fatalf("Step() = %q, want no answer", got)
	}
}
