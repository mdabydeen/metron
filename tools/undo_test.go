package tools

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// undoEnv is a git repository holding target.txt, with undo turned on.
func undoEnv(t *testing.T) Env {
	t.Helper()
	gitRepo(t)
	env := defaultEnv(t)
	env.Undo = &UndoLog{}
	env.Undo.Begin()
	return env
}

func patch(t *testing.T, env Env, diff string) {
	t.Helper()
	if got, err := env.ApplyPatch(diff); err != nil || !strings.Contains(got, "successfully") {
		t.Fatalf("ApplyPatch() = %q, %v", got, err)
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const original = "alpha\nbeta\ngamma\n"

func TestUndoReversesATask(t *testing.T) {
	env := undoEnv(t)
	if err := os.Mkdir("only", 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "only/gone.txt", "bye\n")
	patch(t, env, goodDiff)
	patch(t, env, "--- a/only/gone.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-bye\n")
	env.EditFile("new.txt", "", "created\n")

	files, err := env.UndoLast()
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"new.txt", "only/gone.txt", "target.txt"}; !slices.Equal(files, want) {
		t.Errorf("UndoLast() = %v, want %v", files, want)
	}
	if contents(t, "target.txt") != original || contents(t, "only/gone.txt") != "bye\n" || fileExists("new.txt") {
		t.Error("the files were not put back")
	}
	if files, err := env.UndoLast(); files != nil || err != nil {
		t.Errorf("second UndoLast() = %v, %v, want nothing left", files, err)
	}
}

func TestUndoReversesARename(t *testing.T) {
	env := undoEnv(t)
	patch(t, env, "diff --git a/target.txt b/moved.txt\nsimilarity index 100%\nrename from target.txt\nrename to moved.txt\n")
	if _, err := env.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if contents(t, "target.txt") != original || fileExists("moved.txt") {
		t.Fatal("the rename was not reversed")
	}
}

func TestUndoGoesBackOneTaskAtATime(t *testing.T) {
	env := undoEnv(t)
	env.EditFile("target.txt", "alpha", "one")
	env.Undo.Begin()
	env.EditFile("target.txt", "one", "two")
	env.Undo.Begin() // a task without edits

	for _, want := range []string{"one\nbeta\ngamma\n", original} {
		if _, err := env.UndoLast(); err != nil {
			t.Fatal(err)
		}
		if got := contents(t, "target.txt"); got != want {
			t.Fatalf("target.txt = %q, want %q", got, want)
		}
	}
}

func TestUndoKeepsUncommittedWorkFromBeforeTheTask(t *testing.T) {
	env := undoEnv(t)
	writeFile(t, "target.txt", "my work\n")
	env.EditFile("target.txt", "my work", "model work")
	if _, err := env.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, "target.txt"); got != "my work\n" {
		t.Fatalf("target.txt = %q, want the earlier uncommitted work", got)
	}
}

func TestUndoRefusesToOverwriteLaterChanges(t *testing.T) {
	for name, interfere := range map[string]func(t *testing.T, env Env){
		"changed after the task": func(t *testing.T, env Env) {
			writeFile(t, "target.txt", "mine\n")
		},
		"changed during the task": func(t *testing.T, env Env) {
			writeFile(t, "target.txt", "mine\n")
			env.EditFile("target.txt", "mine", "theirs")
		},
		"replaced by a symlink": func(t *testing.T, env Env) {
			if err := os.Rename("target.txt", "elsewhere.txt"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("elsewhere.txt", "target.txt"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := undoEnv(t)
			env.EditFile("new.txt", "", "created\n")
			env.EditFile("target.txt", "alpha", "ALPHA")
			interfere(t, env)
			before := contents(t, "target.txt")

			if _, err := env.UndoLast(); err == nil || !strings.Contains(err.Error(), "nothing was undone") {
				t.Fatalf("UndoLast() error = %v, want a conflict", err)
			}
			if contents(t, "target.txt") != before || !fileExists("new.txt") {
				t.Error("a refused undo changed files")
			}
		})
	}
}

func TestUndoSaysWhenAFileWasTooLargeToKeep(t *testing.T) {
	env := undoEnv(t)
	writeFile(t, "target.txt", original+strings.Repeat("x\n", maxEditFileBytes/2))
	patch(t, env, "--- a/target.txt\n+++ b/target.txt\n@@ -1,2 +1,2 @@\n-alpha\n+ALPHA\n beta\n")
	if _, err := env.UndoLast(); err == nil || !strings.Contains(err.Error(), "cannot be restored") {
		t.Fatalf("UndoLast() error = %v, want the reason", err)
	}
}

func TestUndoPutsEverythingBackWhenItFailsPartWay(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	env := undoEnv(t)
	if err := os.Mkdir("zdir", 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "zdir/b.txt", "b\n")
	env.EditFile("target.txt", "alpha", "ALPHA")
	env.EditFile("zdir/b.txt", "b", "B")
	if err := os.Chmod("zdir", 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(env.Root, "zdir"), 0o755) })

	if _, err := env.UndoLast(); err == nil || !strings.Contains(err.Error(), "undo failed") {
		t.Fatalf("UndoLast() error = %v, want the write failure", err)
	}
	if got := contents(t, "target.txt"); got != "ALPHA\nbeta\ngamma\n" {
		t.Fatalf("target.txt = %q, want the half-done undo reversed", got)
	}
}

func TestRestoreStateReportsABlockedDirectory(t *testing.T) {
	workdir(t)
	writeFile(t, "file", "x")
	if err := restoreState("file/child", fileState{exists: true}); err == nil {
		t.Fatal("restoreState() = nil error under a file")
	}
}

func TestAnEditThatChangesNothingBackIsForgotten(t *testing.T) {
	env := undoEnv(t)
	env.EditFile("target.txt", "alpha", "ALPHA")
	env.EditFile("target.txt", "ALPHA", "alpha")
	if files, err := env.UndoLast(); files != nil || err != nil {
		t.Fatalf("UndoLast() = %v, %v, want nothing to undo", files, err)
	}
}

func TestUndoKeepsABoundedHistory(t *testing.T) {
	env := undoEnv(t)
	big := strings.Repeat("x", maxEditFileBytes-10)
	for i := range maxUndoTasks + 2 {
		env.Undo.Begin()
		env.EditFile(string(rune('a'+i))+".txt", "", "small\n")
	}
	if got := len(env.Undo.tasks); got != maxUndoTasks {
		t.Errorf("kept %d tasks, want %d", got, maxUndoTasks)
	}
	for i := range 5 {
		env.Undo.Begin()
		env.EditFile("big"+string(rune('a'+i))+".txt", "", big)
	}
	if got := env.Undo.bytes(); got > maxUndoBytes || got == 0 {
		t.Errorf("kept %d bytes, want at most %d", got, maxUndoBytes)
	}
}

func TestUndoIsOptional(t *testing.T) {
	gitRepo(t)
	env := defaultEnv(t)
	env.EditFile("target.txt", "alpha", "ALPHA")
	if files, err := env.UndoLast(); files != nil || err != nil {
		t.Fatalf("UndoLast() = %v, %v without a log", files, err)
	}
	env.Undo = &UndoLog{} // no task begun
	env.EditFile("target.txt", "ALPHA", "alpha")
	if files, err := env.UndoLast(); len(files) != 1 || err != nil {
		t.Fatalf("UndoLast() = %v, %v, want the edit recorded anyway", files, err)
	}
}

func TestApplyPatchDropsTheSymbolIndex(t *testing.T) {
	env := undoEnv(t)
	writeFile(t, ".tags", "stale\n")
	patch(t, env, goodDiff)
	if fileExists(".tags") {
		t.Fatal(".tags still describes the file as it was")
	}
}
