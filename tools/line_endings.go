package tools

import (
	"bytes"
	"os/exec"
	"strings"
)

// usesCRLF reports whether every line ends in CRLF. A file with both kinds is
// not converted, because lines the edit does not touch would change.
func usesCRLF(data []byte) bool {
	n := bytes.Count(data, []byte("\n"))
	return n > 0 && n == bytes.Count(data, []byte("\r\n"))
}

func toLF(s string) string   { return strings.ReplaceAll(s, "\r\n", "\n") }
func toCRLF(s string) string { return strings.ReplaceAll(toLF(s), "\n", "\r\n") }

// gitApply prepares a git apply that keeps the line endings files already have.
// Left to the user's own core.autocrlf, git may rewrite every line of an LF
// file, or refuse a patch for a CRLF one because the diff has no CRs.
func (e Env) gitApply(diff string, args ...string) *exec.Cmd {
	setting := "core.autocrlf=false"
	if e.allCRLF(patchTargets(diff)) {
		setting = "core.autocrlf=true"
	}
	cmd := exec.Command("git", append([]string{"-c", setting, "apply"}, args...)...)
	cmd.Dir = e.Root
	cmd.Stdin = strings.NewReader(diff)
	return cmd
}

// allCRLF reports whether the paths that exist all use CRLF, and at least one
// does.
func (e Env) allCRLF(paths []string) bool {
	found := false
	for _, path := range paths {
		resolved, err := e.resolve(path)
		if err != nil {
			return false
		}
		state, err := readState(resolved)
		if err != nil {
			return false
		}
		if state.exists {
			if !usesCRLF(state.data) {
				return false
			}
			found = true
		}
	}
	return found
}
