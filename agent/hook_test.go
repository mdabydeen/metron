package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABlockedCallDoesNotRun(t *testing.T) {
	a, _, _ := checkedAgent(t, 0, edit("", "good\n"), answer("ok"))
	hook := filepath.Join(t.TempDir(), "hook")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho not today\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.opts.Env.Hook = []string{hook}
	var progress strings.Builder
	a.opts.Progress = &progress
	if _, err := a.Step(t.Context(), "write it"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("a.txt"); !os.IsNotExist(err) {
		t.Error("the edit was made")
	}
	if last := a.messages[len(a.messages)-2]; last.Role != "tool" || !strings.Contains(last.Content, "not today") {
		t.Errorf("the model was told %q", last.Content)
	}
	if !strings.Contains(progress.String(), "[blocked by pre_tool_hook: edit_file]") {
		t.Errorf("progress = %q", progress.String())
	}
}
