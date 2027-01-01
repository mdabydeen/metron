package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// checkedAgent verifies with "check", a script that passes once a.txt says good.
func checkedAgent(t *testing.T, repairs int, replies ...llm.Message) (*Agent, *fakeChatter, *strings.Builder) {
	t.Helper()
	dir := equipped(t)
	script := "#!/bin/sh\nread -r line < a.txt\n[ \"$line\" = good ] && exit 0\necho \"a.txt says $line\"\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "bin", "check"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	progress := &strings.Builder{}
	opts := DefaultOptions()
	opts.Env.EditFormat = tools.FormatSearchReplace
	opts.Env.Allowed = tools.ParseAllowlist([]string{"check"})
	opts.VerificationCommands = []string{"check"}
	opts.MaxRepairAttempts = repairs
	opts.Progress = progress
	fake := &fakeChatter{replies: replies}
	return New(fake, opts), fake, progress
}

func edit(search, replace string) llm.Message {
	return toolCall("edit_file", map[string]any{"path": "a.txt", "search": search, "replace": replace})
}

func answer(text string) llm.Message { return llm.Message{Role: "assistant", Content: text} }

func TestChecksPassAfterAnEdit(t *testing.T) {
	a, fake, progress := checkedAgent(t, 1, edit("", "good\n"), answer("done"))
	got, err := a.Step(t.Context(), "write it")
	if got != "done" || err != nil || fake.calls != 2 {
		t.Fatalf("Step() = %q, %v after %d calls", got, err, fake.calls)
	}
	if !strings.Contains(progress.String(), "[check passed: check]") {
		t.Errorf("progress = %q", progress)
	}
}

func TestAFailedCheckIsSentBackForRepair(t *testing.T) {
	a, fake, _ := checkedAgent(t, 1, edit("", "bad\n"), answer("done"), edit("bad", "good"), answer("fixed"))
	got, err := a.Step(t.Context(), "write it")
	if got != "fixed" || err != nil {
		t.Fatalf("Step() = %q, %v", got, err)
	}
	history := fake.seen[2]
	if last := history[len(history)-1]; last.Role != "user" || !strings.Contains(last.Content, "a.txt says bad") {
		t.Fatalf("repair request = %+v, want the check's output", last)
	}
}

func TestChecksThatStillFailAreAnErrorWithTheAnswer(t *testing.T) {
	for repairs, calls := range map[int]int{0: 2, 1: 3} {
		a, fake, _ := checkedAgent(t, repairs, edit("", "bad\n"), answer("done"))
		got, err := a.Step(t.Context(), "write it")
		if got != "done" || err == nil || !strings.Contains(err.Error(), "checks failed") || fake.calls != calls {
			t.Errorf("with %d repairs: Step() = %q, %v after %d calls, want %d", repairs, got, err, fake.calls, calls)
		}
	}
}

func TestChecksDoNotRunWithoutAnEdit(t *testing.T) {
	a, _, progress := checkedAgent(t, 1, edit("", "good\n"), answer("done"))
	for range 2 {
		if _, err := a.Step(t.Context(), "go"); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(progress.String(), "[check"); n != 1 {
		t.Fatalf("checks ran %d times, want only after the edit", n)
	}
}

func TestADeclinedCheckIsSkipped(t *testing.T) {
	a, _, progress := checkedAgent(t, 1, edit("", "bad\n"), answer("done"))
	a.opts.Approve = func(kind, _ string) bool { return kind == "patch" }
	if got, err := a.Step(t.Context(), "write it"); got != "done" || err != nil {
		t.Fatalf("Step() = %q, %v", got, err)
	}
	if !strings.Contains(progress.String(), "[check skipped: check]") {
		t.Errorf("progress = %q", progress)
	}
}

func TestCancellingDuringACheckEndsTheStep(t *testing.T) {
	a, _, _ := checkedAgent(t, 1, edit("", "bad\n"), answer("done"))
	ctx, cancel := context.WithCancel(t.Context())
	a.opts.Approve = func(kind, _ string) bool {
		if kind == "command" {
			cancel()
		}
		return true
	}
	if _, err := a.Step(ctx, "write it"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Step() error = %v, want cancellation", err)
	}
}
