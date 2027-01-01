package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/tools"
)

// customProject is a project with the given files in .metron/commands.
func customProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, customDir), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, customDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestCustomCommandsBecomePrompts(t *testing.T) {
	root := customProject(t, map[string]string{
		"review.md": "Review $ARGUMENTS for bugs.\n", "tidy.md": "Tidy the imports.", "reset.md": "never used", "quit.md": "never used",
	})
	for input, want := range map[string]string{
		"/review a.go b.go": "Review a.go b.go for bugs.",
		"/tidy":             "Tidy the imports.",
		"/tidy in a.go":     "Tidy the imports.\n\nin a.go",
		"/reset":            "", // built-in commands win
		"/quit":             "",
		"/missing":          "",
		"/../secret":        "",
		"plain text":        "",
	} {
		got, ok, err := customCommand(root, input)
		if got != want || ok != (want != "") || err != nil {
			t.Errorf("customCommand(%q) = %q, %v, %v, want %q", input, got, ok, err, want)
		}
	}
	if _, ok, err := customCommand(filepath.Join(root, "gone"), "/tidy"); ok || err != nil {
		t.Errorf("without a project: %v, %v", ok, err)
	}
}

func TestCustomCommandsThatAreRefused(t *testing.T) {
	root := customProject(t, map[string]string{
		"empty.md": " \n", "huge.md": strings.Repeat("x", maxCustomCommand+1), "locked.md": "x",
	})
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.env", filepath.Join(root, customDir, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, customDir, "locked.md"), 0); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"empty", "huge", "link", "locked"} {
		if name == "locked" && os.Geteuid() == 0 {
			continue // root can read it
		}
		if got, ok, err := customCommand(root, "/"+name); got != "" || !ok || err == nil {
			t.Errorf("/%s = %q, %v, %v, want an error", name, got, ok, err)
		}
	}

	outside := t.TempDir()
	linked := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(linked, ".metron")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := customCommand(linked, "/x"); !ok || err == nil {
		t.Errorf("a linked .metron: %v, %v, want an error", ok, err)
	}
}

func TestTheREPLSendsCustomCommands(t *testing.T) {
	root := customProject(t, map[string]string{"review.md": "/ Review $ARGUMENTS.", "empty.md": ""})
	bot := &fakeStepper{reply: "fine"}
	var out strings.Builder
	run(t.Context(), replFor("/review a.go\n/empty\n/nope\n/help\n"), &out, config.Defaults(), "", tools.Env{Root: root}, bot, false)
	if len(bot.prompts) != 1 || bot.prompts[0] != "/ Review a.go." {
		t.Errorf("prompts = %q", bot.prompts)
	}
	for _, want := range []string{"empty.md is empty", `Unknown command "/nope"`, "Your own commands, from .metron/commands: /empty, /review"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output = %q, want %q", out.String(), want)
		}
	}
}
