package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/internal/session"
	"github.com/mdabydeen/metron/llm"
)

// checkedConversation reports the given check results.
type checkedConversation struct {
	*fakeConversation
	statuses []string
}

func (c checkedConversation) Report() agent.Report {
	var r agent.Report
	for _, s := range c.statuses {
		r.Checks = append(r.Checks, agent.Check{Status: s})
	}
	return r
}

func TestStatisticsAreKeptOnlyWhenTurnedOn(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), false)
	if _, err := r.Step(t.Context(), "hi"); err != nil {
		t.Fatal(err)
	}
	if got := repl(r, "/stats"); !strings.Contains(got, "No statistics yet") {
		t.Fatalf("/stats = %q", got)
	}

	r.stats = true
	bot.usage = llm.Usage{PromptTokens: 50, GenTokens: 4}
	for _, statuses := range [][]string{{"passed", "skipped"}, {"passed", "failed"}, nil} {
		r.conversation = checkedConversation{bot, statuses}
		if _, err := r.Step(t.Context(), "hi"); err != nil {
			t.Fatal(err)
		}
	}
	bot.err = errors.New("crashed")
	_, _ = r.Step(t.Context(), "hi")

	want := "4 requests, 3 completed, checks 1 passed / 1 failed, 200 prompt / 16 generated tokens"
	if got := repl(r, "/stats"); !strings.Contains(got, want) {
		t.Errorf("/stats = %q, want %q", got, want)
	}
	if got := repl(r, "/clear-stats"); !strings.Contains(got, "cleared") {
		t.Errorf("/clear-stats = %q", got)
	}
	if got := repl(r, "/stats"); !strings.Contains(got, "No statistics yet") {
		t.Errorf("/stats after clearing = %q", got)
	}
}

func TestStatisticsFailuresAreReported(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, session.Dir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r, _, errOut := testRecorder(t, root, false)
	r.stats = true
	for range 2 {
		if _, err := r.Step(t.Context(), "hi"); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(errOut.String(), "statistics not saved"); n != 1 {
		t.Errorf("warned %d times, want once: %q", n, errOut.String())
	}
	if got := repl(r, "/stats"); !strings.Contains(got, "must be a real directory") {
		t.Errorf("/stats = %q", got)
	}
}
