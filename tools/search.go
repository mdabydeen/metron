package tools

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SearchOptions narrows a search. The zero value searches the whole project.
type SearchOptions struct {
	Path    string // file or directory to search
	Glob    string // ripgrep glob a file must match
	Literal bool   // match the pattern as plain text, not a regular expression
}

// SearchText greps the project, capped at SearchMaxPerFile matches per file and
// SearchMaxMatches results overall, to preserve the model's context window.
//
// Only the per-file cap can be delegated to ripgrep: -m and --max-count are the
// same flag, and it is per file, so the overall budget has to be applied here.
//
// The pattern is passed after a `--` separator. Without it a model-supplied
// pattern beginning with a dash -- "--files", say -- is parsed by ripgrep as a
// flag, which silently changes what the tool does and bypasses the match
// budget entirely.
//
// An optional SearchOptions narrows where and how it looks.
func (e Env) SearchText(pattern string, options ...SearchOptions) (string, error) {
	var opts SearchOptions
	if len(options) > 0 {
		opts = options[0]
	}
	path := "."
	if opts.Path != "" {
		resolved, err := e.resolve(opts.Path)
		if err != nil {
			return "", err
		}
		// Relative, so results do not repeat the operator's home directory.
		path = "." + strings.TrimPrefix(resolved, e.Root)
	}
	// --with-filename: ripgrep drops the name when it is given a single file.
	args := []string{"-n", "--with-filename", "--max-count=" + strconv.Itoa(e.Budgets.SearchMaxPerFile)}
	if opts.Literal {
		args = append(args, "--fixed-strings")
	}
	if opts.Glob != "" {
		args = append(args, "--glob="+opts.Glob)
	}
	args = append(args, e.policy().RGArgs()...)
	cmd := exec.Command("rg", append(args, "--", pattern, path)...)
	cmd.Dir = e.Root
	out, err := capture(cmd)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "No matches found.", nil
		}
		if missing := missingBinary(err, "ripgrep (rg)", "search_text",
			"use find_symbol to locate definitions instead"); missing != nil {
			return "", missing
		}
		return "", fmt.Errorf("ripgrep error: %s", string(out))
	}

	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return "No matches found.", nil
	}

	lines := slices.DeleteFunc(strings.Split(trimmed, "\n"), func(line string) bool {
		match := searchLocation.FindStringSubmatch(line)
		if match == nil {
			return false
		}
		_, err := e.resolve(match[1])
		return err != nil
	})
	if len(lines) == 0 {
		return "No matches found.", nil
	}
	if len(lines) > e.Budgets.SearchMaxMatches {
		lines = lines[:e.Budgets.SearchMaxMatches]
		lines = append(lines, fmt.Sprintf("[truncated to %d matches; narrow the pattern]",
			e.Budgets.SearchMaxMatches))
	}
	// One minified line can be larger than the rest of the context.
	for i, line := range lines {
		lines[i] = clipLine(line, e.Budgets.MaxLineChars)
	}
	return strings.Join(lines, "\n"), nil
}

// searchLocation captures the path from a ripgrep "path:line:" prefix.
var searchLocation = regexp.MustCompile(`^(.+?):[0-9]+:`)
