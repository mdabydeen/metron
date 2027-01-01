package main

import (
	"os"
	"strings"
	"testing"
)

func (f *fakeConversation) SetPlanMode(on bool) { f.plan = on }
func (f *fakeConversation) PlanMode() bool      { return f.plan }

func TestPlanCommandToggles(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), false)
	for _, on := range []bool{true, false} {
		got := repl(r, "/plan")
		if bot.plan != on || strings.Contains(got, "is on") != on {
			t.Errorf("/plan = %q, plan mode %v, want %v", got, bot.plan, on)
		}
	}
	if got := repl(r, "/planet"); !strings.Contains(got, "Unknown command") {
		t.Errorf("/planet = %q", got)
	}
}

func TestPlanFlagBeatsYes(t *testing.T) {
	patchingServer(t)
	if code, _, errOut := runJSON(t, "-p", "change it", "--yes", "--plan"); code != 0 || !strings.Contains(errOut.String(), "[refused: apply_patch]") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	if b, err := os.ReadFile("target.txt"); err != nil || string(b) != "alpha\n" {
		t.Fatalf("target.txt = %q, %v, want it untouched", b, err)
	}
}
