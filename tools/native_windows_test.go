//go:build windows

package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// windowsProject is a project with src\a.go (CRLF), .env and .git\config.
func windowsProject(t *testing.T) Env {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(root, "project with spaces")
	for name, body := range map[string]string{`src\a.go`: "one\r\ntwo\r\n", ".env": "SECRET=1\r\n", `.git\config`: "[core]\r\n"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Env{Root: root, Budgets: DefaultBudgets(), Undo: &UndoLog{}, ExcludedPaths: []string{".env"}}
}

func TestWindowsEditAndUndoKeepLineEndings(t *testing.T) {
	env := windowsProject(t)
	path := filepath.Join(env.Root, "src", "a.go")
	env.Undo.Begin()
	result := env.EditFile(`src\a.go`, "one", "three")
	if b, err := os.ReadFile(path); err != nil || string(b) != "three\r\ntwo\r\n" {
		t.Fatalf("after the edit: %q, %v (%s)", b, err, result)
	}
	if _, err := env.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "one\r\ntwo\r\n" {
		t.Fatalf("after undo: %q, %v", b, err)
	}
}

func TestWindowsSpellingsDoNotAvoidThePathRules(t *testing.T) {
	env := windowsProject(t)
	for _, path := range []string{
		`..\outside`, `C:\Windows\win.ini`, `C:outside`, `\\localhost\C$\Windows\win.ini`, `\\?\C:\Windows\win.ini`,
		`.env`, `.ENV`, `.env.`, `.env `, `.env::$DATA`, `src\..\.env`, `src/../.env`,
		`.git\config`, `.GIT\config`, `.git.\config`, `.git \config`, `GIT~1\config`, `.git::$INDEX_ALLOCATION\config`,
	} {
		if got, err := env.ViewSlice(path, 1, 5); err == nil {
			t.Errorf("ViewSlice(%q) = %q, want it refused", path, got)
		}
		if got := env.EditFile(path, "", "x"); !strings.Contains(got, "failed") && !strings.Contains(got, "refused") && !strings.Contains(got, "rejected") {
			t.Logf("EditFile(%q) = %q", path, got)
		}
	}
	for name, want := range map[string]string{".env": "SECRET=1\r\n", `.git\config`: "[core]\r\n"} {
		if b, err := os.ReadFile(filepath.Join(env.Root, name)); err != nil || string(b) != want {
			t.Errorf("%s = %q, %v, want it untouched", name, b, err)
		}
	}
}

func TestWindowsTimeoutStopsChildProcesses(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := windowsProject(t)
	marker := filepath.Join(env.Root, "survived")
	t.Setenv("METRON_TEST_ROLE", "parent")
	t.Setenv("METRON_TEST_MARKER", marker)
	env.Allowed = ParseAllowlist([]string{self})
	env.Budgets.CommandTimeout = 2 * time.Second
	got := env.RunCommand(t.Context(), self+" -test.run=^TestWindowsHelperProcess$")
	if !strings.Contains(got, "timed out") || !strings.Contains(got, "child started") {
		t.Fatalf("RunCommand() = %q", got)
	}
	time.Sleep(5 * time.Second)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("the child outlived the timeout: %v", err)
	}
}

// TestWindowsHelperProcess is the parent and child started by the test above.
func TestWindowsHelperProcess(t *testing.T) {
	switch os.Getenv("METRON_TEST_ROLE") {
	case "parent":
		cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsHelperProcess$")
		cmd.Env = append(os.Environ(), "METRON_TEST_ROLE=child")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		fmt.Println("child started")
		_ = cmd.Wait()
	case "child":
		time.Sleep(5 * time.Second)
		_ = os.WriteFile(os.Getenv("METRON_TEST_MARKER"), nil, 0o600)
	}
}
