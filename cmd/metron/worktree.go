package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mdabydeen/metron/internal/session"
)

var worktreeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,47}$`)

// openWorktree returns the named git worktree of the repository at root, creating
// it from the last commit if needed. It is a full checkout on its own branch, so
// nothing done in it touches the files at root.
func openWorktree(root, name string) (path, branch string, err error) {
	if !worktreeName.MatchString(name) {
		return "", "", errors.New("a worktree name has up to 48 letters, digits, - and _, and starts with a letter or digit")
	}
	branch = "metron/" + name
	path = filepath.Join(root, session.Dir, "worktrees", name)
	if _, err := os.Lstat(path); err == nil {
		return path, branch, checkWorktree(path, branch)
	}
	// This also keeps the new directory out of git status.
	if err := session.Prepare(root); err != nil {
		return "", "", err
	}
	_, err = gitOutput(root, "worktree", "add", "-b", branch, path, "HEAD")
	return path, branch, err
}

// checkWorktree confirms that path is a worktree of its own, still on branch. In
// any other directory git would answer for the repository around it.
func checkWorktree(path, branch string) error {
	top, err := gitOutput(path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if filepath.FromSlash(top) != path { // git prints slashes on Windows too
		return fmt.Errorf("%s is not a git worktree; move it away or choose another name", path)
	}
	if on, err := gitOutput(path, "symbolic-ref", "--short", "HEAD"); err != nil || on != branch {
		return fmt.Errorf("%s is no longer on branch %s", path, branch)
	}
	return nil
}

// gitOutput runs git without the repository's hooks.
func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=" + os.DevNull}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, text)
	}
	return text, nil
}
