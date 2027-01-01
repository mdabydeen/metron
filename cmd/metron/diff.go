package main

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// showDiff shows what has changed in the project since the last commit. It runs
// none of the diff programs a user or repository may have configured.
func showDiff(out io.Writer, root string) error {
	diff, err := gitOutput(root, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "HEAD")
	if err != nil {
		return err
	}
	// The symbol index is metron's own.
	added, err := gitOutput(root, "ls-files", "--others", "--exclude-standard", "--exclude=.tags")
	if err != nil {
		return err
	}
	if diff == "" && added == "" {
		fmt.Fprintln(out, "Nothing has changed since the last commit.")
		return nil
	}
	if diff != "" {
		fmt.Fprintln(out, printable(diff))
	}
	if added != "" {
		fmt.Fprintf(out, "New files, not in git yet:\n%s\n", printable(added))
	}
	return nil
}

// printable drops control characters, so that file contents cannot send
// commands to the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
