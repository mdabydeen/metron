package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// blockQuote opens and closes a request of several lines.
const blockQuote = `"""`

// readInput reads one request: a line, a paste of several, or everything between
// two blockQuotes. block is true for more than a line, which is never taken for a command. ok is false
// at the end of input, and an unfinished block is not sent.
func readInput(scanner *bufio.Scanner, out io.Writer) (input string, block, ok bool) {
	if !scanner.Scan() {
		return "", false, false
	}
	line := strings.TrimSpace(typed(scanner))
	text, block := strings.CutPrefix(line, blockQuote)
	if !block {
		return line, strings.Contains(line, "\n"), true
	}
	for !strings.HasSuffix(strings.TrimSpace(text), blockQuote) {
		fmt.Fprint(out, "... ")
		if !scanner.Scan() {
			return "", false, false
		}
		text += "\n" + typed(scanner)
	}
	text = strings.TrimSuffix(strings.TrimSpace(text), blockQuote)
	return strings.TrimSpace(text), true, true
}

// typed is the line just read, with the line breaks of a paste put back.
func typed(scanner *bufio.Scanner) string {
	return strings.ReplaceAll(scanner.Text(), pastedNewline, "\n")
}
