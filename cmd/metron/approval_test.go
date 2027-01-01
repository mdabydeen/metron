package main

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
)

func TestPatchesAndCommandsAreApprovedSeparately(t *testing.T) {
	patches := config.Config{AutoApprovePatches: true}
	commands := config.Config{AutoApproveCommands: true}
	both := config.Config{AutoApprovePatches: true, AutoApproveCommands: true}
	for name, tc := range map[string]struct {
		cfg            config.Config
		f              flags
		patch, command bool
	}{
		"nothing granted":              {},
		"--yes":                        {f: flags{yes: true}, patch: true},
		"--yes-commands":               {f: flags{yesCommands: true}, command: true},
		"config patches":               {cfg: patches, patch: true},
		"config commands":              {cfg: commands, command: true},
		"one-shot ignores config":      {cfg: both, f: flags{prompt: "go"}},
		"one-shot --yes":               {cfg: both, f: flags{prompt: "go", yes: true}, patch: true},
		"one-shot with --yes-commands": {f: flags{prompt: "go", yesCommands: true}, command: true},
	} {
		t.Run(name, func(t *testing.T) {
			// Empty input: a prompt that is asked counts as a no.
			ok := approver(tc.cfg, tc.f, io.Discard, bufio.NewScanner(strings.NewReader("")))
			if got := ok("patch", "diff"); got != tc.patch {
				t.Errorf("patch approved = %v, want %v", got, tc.patch)
			}
			if got := ok("command", "go test"); got != tc.command {
				t.Errorf("command approved = %v, want %v", got, tc.command)
			}
			if ok("something new", "") {
				t.Error("an unknown effect was approved")
			}
		})
	}
}

func TestApproverAsksTheOperator(t *testing.T) {
	var out strings.Builder
	ok := approver(config.Config{}, flags{}, &out, bufio.NewScanner(strings.NewReader("y\n")))
	if !ok("command", "go test") || !strings.Contains(out.String(), "Run this command?") {
		t.Fatalf("prompt = %q, want the operator asked and obeyed", out.String())
	}
}
