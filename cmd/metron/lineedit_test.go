package main

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func editing(keys string, history ...string) (*lineEdit, *strings.Builder) {
	var out strings.Builder
	return &lineEdit{in: bufio.NewReader(strings.NewReader(keys)), out: &out, columns: 80, history: history}, &out
}

func TestKeysEditTheLine(t *testing.T) {
	const left, right = "\x1b[D", "\x1b[C"
	for name, tc := range map[string]struct{ keys, want string }{
		"typing":                {"héllo", "héllo"},
		"backspace":             {"abc\x7f\x08", "a"},
		"backspace at start":    {"\x7fa", "a"},
		"arrows":                {"ac" + left + "b" + right + "d", "abcd"},
		"arrows at the ends":    {left + "a" + right + "b", "ab"},
		"application arrows":    {"ac\x1bODb\x1bOCd", "abcd"},
		"Ctrl-B and Ctrl-F":     {"ac\x02b\x06d", "abcd"},
		"home and end":          {"b\x1b[Ha\x1b[Fc\x01_\x05_", "_abc_"},
		"delete":                {"abc\x01\x1b[3~\x04", "c"},
		"delete at end":         {"a\x1b[3~", "a"},
		"Ctrl-K":                {"abc" + left + "\x0b", "ab"},
		"Ctrl-U":                {"abc" + left + "\x15", "c"},
		"Ctrl-W":                {"one two  \x17", "one "},
		"word left":             {"one two\x1bb\x1b[1;5D_", "_one two"},
		"word right":            {"one two\x01\x1bf_\x1b[1;5C_", "one_ two_"},
		"Alt-Backspace":         {"one two\x1b\x7fb", "one b"},
		"escape, then Enter":    {"a\x1b", "a"},
		"unknown sequence":      {"a\x1b[15~\x1bxb", "ab"},
		"control characters":    {"a\x00\x1ab\tc", "ab\tc"},
		"paste keeps its lines": {"a\x1b[200~x\r\ny\rz\x1e\x1b[201~b", "ax\ny\nzb"},
	} {
		e, _ := editing(tc.keys + "\r")
		if err := e.run(); err != nil || string(e.text) != tc.want {
			t.Errorf("%s: %q, %v, want %q", name, string(e.text), err, tc.want)
		}
	}
}

func TestEarlierRequestsComeBack(t *testing.T) {
	const up, down = "\x1b[A", "\x1b[B"
	for name, tc := range map[string]struct{ keys, want string }{
		"latest":             {up, "second"},
		"stops at the first": {up + up + up, "first"},
		"back to the draft":  {"draft" + up + up + down + down + down, "draft"},
		"Ctrl-P and Ctrl-N":  {"\x10\x10\x0e!", "second!"},
	} {
		e, _ := editing(tc.keys+"\n", "first", "second")
		if err := e.run(); err != nil || string(e.text) != tc.want {
			t.Errorf("%s: %q, %v, want %q", name, string(e.text), err, tc.want)
		}
	}
}

func TestALineCanEndWithoutEnter(t *testing.T) {
	for keys, want := range map[string]error{
		"abc\x03": errInterrupted, "\x04": io.EOF, "abc": io.EOF, "\x1b": io.EOF, "\x1b[": io.EOF, "\x1b[200~abc": io.EOF,
	} {
		e, _ := editing(keys)
		if err := e.run(); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", keys, err, want)
		}
	}
}

func TestTextThatDoesNotFitIsRefusedWhole(t *testing.T) {
	e, out := editing("ab\x1b[200~" + strings.Repeat("x", maxTyped-1) + "\x1b[201~\r")
	if err := e.run(); err != nil || string(e.text) != "ab" || !strings.Contains(out.String(), "\a") {
		t.Errorf("%d characters, %v, want the paste refused with a beep", len(e.text), err)
	}
}

func TestDrawShowsThePartAroundTheCursor(t *testing.T) {
	for name, tc := range map[string]struct {
		text                  string
		cursor, prompt, width int
		want                  string
	}{
		"all of it":       {"abc", 1, 4, 80, "\r\x1b[4C\x1b[Kabc\r\x1b[5C"},
		"end of a long":   {"0123456789abcdef", 16, 0, 11, "\r\x1b[K6789abcdef\r\x1b[10C"},
		"start of a long": {"0123456789abcdef", 0, 0, 11, "\r\x1b[K0123456789\r"},
		"wide characters": {"日本語", 2, 0, 80, "\r\x1b[K日本語\r\x1b[4C"},
		"line breaks":     {"a\n\tb", 0, 0, 80, "\r\x1b[Ka↵ b\r"},
		"combining marks": {"e\u0301x", 2, 0, 80, "\r\x1b[Ke\u0301x\r\x1b[1C"},
	} {
		e, out := editing("")
		e.text, e.cursor, e.promptWidth, e.columns = []rune(tc.text), tc.cursor, tc.prompt, tc.width
		e.draw()
		if out.String() != tc.want {
			t.Errorf("%s: %q, want %q", name, out.String(), tc.want)
		}
	}
}
