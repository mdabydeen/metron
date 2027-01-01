package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// uncheckedStepper answers, but reports that its checks failed.
type uncheckedStepper struct{ fakeStepper }

func (*uncheckedStepper) Step(context.Context, string) (string, error) {
	return "my answer", errors.New("checks failed")
}

func TestAFailedCheckStillShowsTheAnswer(t *testing.T) {
	var out, errOut strings.Builder
	if code := oneShot(t.Context(), &out, &errOut, testEnv(t), &uncheckedStepper{}, "go"); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if out.String() != "my answer\n" || !strings.Contains(errOut.String(), "checks failed") {
		t.Errorf("stdout = %q, stderr = %q", out.String(), errOut.String())
	}

	out.Reset()
	run(t.Context(), replFor("go\n"), &out, cfgFor("m"), "", testEnv(t), &uncheckedStepper{}, false)
	if !strings.Contains(out.String(), "my answer") || !strings.Contains(out.String(), "Error: checks failed") {
		t.Errorf("REPL printed %q", out.String())
	}
}
