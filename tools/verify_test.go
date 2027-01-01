package tools

import "testing"

func TestCommandPassedReadsRunCommandsOwnStatus(t *testing.T) {
	workdir(t)
	shimDir(t, map[string]string{"ok": "exit 0\n", "bad": "echo 'exit status 0'\nexit 1\n"})
	env := defaultEnv(t)
	env.Allowed = ParseAllowlist([]string{"ok", "bad", "missing"})
	for command, want := range map[string]bool{"ok": true, "bad": false, "missing": false, "refused": false} {
		if got := CommandPassed(command, env.RunCommand(t.Context(), command)); got != want {
			t.Errorf("CommandPassed(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestUndoLogKnowsWhetherTheTaskChangedFiles(t *testing.T) {
	env := undoEnv(t)
	if env.Undo.Changed() {
		t.Error("Changed() = true before any edit")
	}
	env.EditFile("target.txt", "alpha", "ALPHA")
	if !env.Undo.Changed() {
		t.Error("Changed() = false after an edit")
	}
	env.Undo.Begin()
	if env.Undo.Changed() {
		t.Error("Changed() = true in a new task")
	}
}

func TestChangedFilesNamesTheTasksFiles(t *testing.T) {
	env := undoEnv(t)
	if got := env.ChangedFiles(); got == nil || len(got) != 0 {
		t.Errorf("ChangedFiles() = %#v before any edit, want an empty list", got)
	}
	env.EditFile("target.txt", "alpha", "ALPHA")
	if got := env.ChangedFiles(); len(got) != 1 || got[0] != "target.txt" {
		t.Errorf("ChangedFiles() = %v, want target.txt", got)
	}
}
