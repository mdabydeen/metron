package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// committedRepo is a repository with target.txt committed, and a hook that
// leaves a mark if it runs.
func committedRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	writeGitRepoForTest(t)
	hook := filepath.Join(dir, ".git", "hooks", "post-checkout")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+dir+"/hook-ran'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitOutput(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpenWorktreeCreatesAndReuses(t *testing.T) {
	root := committedRepo(t)
	path, branch, err := openWorktree(root, "fix-1")
	if err != nil {
		t.Fatal(err)
	}
	if branch != "metron/fix-1" || mustGit(t, path, "symbolic-ref", "--short", "HEAD") != branch {
		t.Errorf("branch = %q", branch)
	}
	if status := mustGit(t, root, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want the original checkout clean and no hook run", status)
	}
	if err := os.WriteFile(filepath.Join(path, "kept.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if again, _, err := openWorktree(root, "fix-1"); err != nil || again != path {
		t.Fatalf("second openWorktree() = %q, %v", again, err)
	}
	if _, err := os.Stat(filepath.Join(path, "kept.txt")); err != nil {
		t.Error("reopening lost work in the worktree")
	}
}

func TestOpenWorktreeRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		arg, want string
		prepare   func(t *testing.T, root, path string)
	}{
		"a path as a name": {"../up", "a worktree name has", nil},
		"a plain directory": {"w", "not a git worktree", func(t *testing.T, _, path string) {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		"a file": {"w", "git rev-parse", func(t *testing.T, _, path string) {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		"another branch": {"w", "no longer on branch", func(t *testing.T, root, path string) {
			if _, _, err := openWorktree(root, "w"); err != nil {
				t.Fatal(err)
			}
			mustGit(t, path, "checkout", "-q", "-b", "other")
		}},
		"an unusable state directory": {"w", "real directory", func(t *testing.T, root, _ string) {
			if err := os.WriteFile(filepath.Join(root, ".metron"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		"a branch that exists": {"w", "already exists", func(t *testing.T, root, _ string) {
			mustGit(t, root, "branch", "metron/w")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			root := committedRepo(t)
			if tc.prepare != nil {
				tc.prepare(t, root, filepath.Join(root, ".metron", "worktrees", "w"))
			}
			if _, _, err := openWorktree(root, tc.arg); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("openWorktree() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestWorktreeFlagKeepsEditsOutOfTheCheckout(t *testing.T) {
	patchingServer(t)
	code, _, errOut := runJSON(t, "-p", "change it", "--yes", "--worktree", "w")
	if code != 0 || !strings.Contains(errOut.String(), "on branch metron/w") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	for path, want := range map[string]string{"target.txt": "alpha\n", ".metron/worktrees/w/target.txt": "omega\n"} {
		if b, err := os.ReadFile(path); err != nil || string(b) != want {
			t.Errorf("%s = %q, %v, want %q", path, b, err, want)
		}
	}

	// The symbol index must not stop git removing the worktree afterwards.
	mustGit(t, ".metron/worktrees/w", "checkout", "-q", "--", ".")
	if err := os.WriteFile(".metron/worktrees/w/.tags", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runJSON(t, "-p", "x", "--worktree", "w")
	mustGit(t, ".", "worktree", "remove", ".metron/worktrees/w")

	if code, _, errOut := runJSON(t, "-p", "x", "--worktree", ".."); code != 1 || !strings.Contains(errOut.String(), "worktree:") {
		t.Errorf("bad name: code %d, stderr %q", code, errOut.String())
	}
}
