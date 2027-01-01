package agent

import (
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func TestInstructionsOpenTheConversationAndSurviveReset(t *testing.T) {
	equipped(t)
	opts := DefaultOptions()
	opts.SystemPromptExtra = "Answer in French."
	opts.Instructions = "Use tabs."
	a := New(&fakeChatter{}, opts)
	a.messages = append(a.messages, llm.Message{Role: "user", Content: "hi"})
	a.Reset()

	if len(a.messages) != 2 || a.seedLen() != 2 {
		t.Fatalf("%d opening messages, %d kept, want 2", len(a.messages), a.seedLen())
	}
	if !strings.HasSuffix(a.messages[0].Content, "\nAnswer in French.") || strings.Contains(a.messages[0].Content, "Use tabs.") {
		t.Errorf("system prompt = %q", a.messages[0].Content)
	}
	if m := a.messages[1]; m.Role != "system" || !strings.Contains(m.Content, "Use tabs.") {
		t.Errorf("second message = %+v, want the project's conventions", m)
	}
}
