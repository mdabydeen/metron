package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// blockQuote opens and closes a request of several lines.
const blockQuote = `"""`

// readInput reads one request: a line, or everything between two blockQuotes.
// block is true for the latter, which is never taken for a command. ok is false
// at the end of input, and an unfinished block is not sent.
func readInput(scanner *bufio.Scanner, out io.Writer) (input string, block, ok bool) {
	if !scanner.Scan() {
		return "", false, false
	}
	line := strings.TrimSpace(scanner.Text())
	text, block := strings.CutPrefix(line, blockQuote)
	if !block {
		return line, false, true
	}
	for !strings.HasSuffix(strings.TrimSpace(text), blockQuote) {
		fmt.Fprint(out, "... ")
		if !scanner.Scan() {
			return "", false, false
		}
		text += "\n" + scanner.Text()
	}
	text = strings.TrimSuffix(strings.TrimSpace(text), blockQuote)
	return strings.TrimSpace(text), true, true
}
