package agent

import (
	"os"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

func TestUndoReversesTheLastTaskAndTellsTheModel(t *testing.T) {
	isolate(t)
	fake := &fakeChatter{replies: []llm.Message{
		toolCall("edit_file", map[string]any{"path": "a.txt", "search": "", "replace": "new\n"}),
		{Role: "assistant", Content: "done"},
	}}
	opts := DefaultOptions()
	opts.Env.EditFormat = tools.FormatSearchReplace
	a := New(fake, opts)
	for _, prompt := range []string{"create a.txt", "thanks"} {
		if _, err := a.Step(t.Context(), prompt); err != nil {
			t.Fatal(err)
		}
	}

	got, err := a.Undo()
	if err != nil || got != "Restored a.txt." {
		t.Fatalf("Undo() = %q, %v", got, err)
	}
	if _, err := os.Stat("a.txt"); !os.IsNotExist(err) {
		t.Fatal("a.txt is still there")
	}

	for _, prompt := range []string{"try again", "and again"} {
		if _, err := a.Step(t.Context(), prompt); err != nil {
			t.Fatal(err)
		}
	}
	prompts := ""
	for _, m := range a.messages {
		if m.Role == "user" {
			prompts += m.Content + "|"
		}
	}
	if strings.Count(prompts, "I undid your edits to a.txt") != 1 || !strings.Contains(prompts, "\n\ntry again|and again|") {
		t.Fatalf("prompts = %q, want the model told once", prompts)
	}
}

func TestUndoReportsNothingToUndoAndConflicts(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	if got, err := a.Undo(); err != nil || got != "Nothing to undo." {
		t.Fatalf("Undo() = %q, %v", got, err)
	}
	a.opts.Env.EditFile("a.txt", "", "new\n")
	if err := os.WriteFile("a.txt", []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Undo(); err == nil {
		t.Fatal("Undo() overwrote a later change")
	}
}
