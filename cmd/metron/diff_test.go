package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/tools"
)

func TestDiffShowsChangesSinceTheLastCommit(t *testing.T) {
	root := committedRepo(t)
	show := func() string {
		var out strings.Builder
		command(&out, "/diff", config.Defaults(), "", tools.Env{Root: root}, &fakeStepper{})
		return out.String()
	}
	if got := show(); !strings.Contains(got, "Nothing has changed") {
		t.Errorf("clean: %q", got)
	}

	for name, body := range map[string]string{"new.txt": "", ".tags": "", "target.txt": "changed \x1b[2J\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := show()
	for _, want := range []string{"+changed [2J", "New files, not in git yet:\nnew.txt\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("/diff = %q, want %q", got, want)
		}
	}
	if strings.ContainsAny(got, "\x1b") || strings.Contains(got, ".tags") {
		t.Errorf("/diff = %q, want no escapes and no index", got)
	}
}

func TestDiffReportsGitFailures(t *testing.T) {
	for name, script := range map[string]string{
		"diff":     "exit 1",
		"ls-files": `case "$*" in *ls-files*) exit 1;; esac`,
	} {
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		var out strings.Builder
		command(&out, "/diff", config.Defaults(), "", tools.Env{Root: t.TempDir()}, &fakeStepper{})
		if !strings.Contains(out.String(), "Error: git "+name) {
			t.Errorf("%s: %q", name, out.String())
		}
	}
}
