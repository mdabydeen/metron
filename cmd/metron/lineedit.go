package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
)

// errInterrupted is returned for Ctrl-C.
var errInterrupted = errors.New("interrupted")

// lineEdit is one line while it is being typed. A line too long for the screen
// scrolls sideways, and a line break inside it is shown as an arrow.
type lineEdit struct {
	in                   *bufio.Reader
	out                  io.Writer
	promptWidth, columns int

	text    []rune
	cursor  int
	history []string
	recall  int    // how many requests back the text is from
	draft   []rune // what was typed before going back
}

// run handles keys until Enter. It returns io.EOF for Ctrl-D on an empty line.
func (e *lineEdit) run() error {
	for {
		key, _, err := e.in.ReadRune()
		if err != nil {
			return err
		}
		switch key {
		case '\r', '\n':
			e.draw() // keys that arrived with it have not been shown
			return nil
		case 0x03: // Ctrl-C
			return errInterrupted
		case 0x04: // Ctrl-D
			if len(e.text) == 0 {
				return io.EOF
			}
			e.remove(e.cursor, e.cursor+1)
		case 0x7f, 0x08: // Backspace
			e.remove(e.cursor-1, e.cursor)
		case 0x01: // Ctrl-A
			e.cursor = 0
		case 0x05: // Ctrl-E
			e.cursor = len(e.text)
		case 0x02: // Ctrl-B
			e.cursor = max(e.cursor-1, 0)
		case 0x06: // Ctrl-F
			e.cursor = min(e.cursor+1, len(e.text))
		case 0x0b: // Ctrl-K
			e.remove(e.cursor, len(e.text))
		case 0x15: // Ctrl-U
			e.remove(0, e.cursor)
		case 0x17: // Ctrl-W
			e.remove(e.wordLeft(), e.cursor)
		case 0x10: // Ctrl-P
			e.browse(1)
		case 0x0e: // Ctrl-N
			e.browse(-1)
		case 0x1b:
			if err := e.escape(); err != nil {
				return err
			}
		default:
			e.insert(string(key))
		}
		// Redraw once for keys that arrived together.
		if e.in.Buffered() == 0 {
			e.draw()
		}
	}
}

// escape handles a key that the terminal sends as several characters.
func (e *lineEdit) escape() error {
	r, _, err := e.in.ReadRune()
	if err != nil {
		return err
	}
	if r < ' ' { // the Escape key, then another key
		return e.in.UnreadRune()
	}
	sequence := string(r)
	if r == '[' || r == 'O' {
		for more := true; more; more = r < '@' || r > '~' {
			if r, _, err = e.in.ReadRune(); err != nil {
				return err
			}
			sequence += string(r)
		}
	}
	switch sequence {
	case "[A", "OA":
		e.browse(1)
	case "[B", "OB":
		e.browse(-1)
	case "[C", "OC":
		e.cursor = min(e.cursor+1, len(e.text))
	case "[D", "OD":
		e.cursor = max(e.cursor-1, 0)
	case "[H", "OH", "[1~", "[7~":
		e.cursor = 0
	case "[F", "OF", "[4~", "[8~":
		e.cursor = len(e.text)
	case "[3~":
		e.remove(e.cursor, e.cursor+1)
	case "b", "[1;5D", "[1;3D":
		e.cursor = e.wordLeft()
	case "f", "[1;5C", "[1;3C":
		e.cursor = e.wordRight()
	case "\x7f": // Alt-Backspace
		e.remove(e.wordLeft(), e.cursor)
	case "[200~":
		return e.paste()
	}
	return nil
}

// paste inserts everything up to the mark that ends a paste.
func (e *lineEdit) paste() error {
	const end = "\x1b[201~"
	var b strings.Builder
	for !strings.HasSuffix(b.String(), end) {
		r, _, err := e.in.ReadRune()
		if err != nil {
			return err
		}
		b.WriteRune(r)
	}
	text := strings.TrimSuffix(b.String(), end)
	e.insert(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text))
	return nil
}

// insert adds text at the cursor, without control characters. Text that does not
// fit is refused whole, with a beep, rather than cut short unnoticed.
func (e *lineEdit) insert(s string) {
	add := slices.DeleteFunc([]rune(s), func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t'
	})
	if len(e.text)+len(add) > maxTyped {
		fmt.Fprint(e.out, "\a")
		return
	}
	e.text = slices.Insert(e.text, e.cursor, add...)
	e.cursor += len(add)
}

// remove deletes the characters from start up to end, if there are any, and
// leaves the cursor where they were.
func (e *lineEdit) remove(start, end int) {
	start, end = max(start, 0), min(end, len(e.text))
	if start < end {
		e.text = slices.Delete(e.text, start, end)
		e.cursor = start
	}
}

func (e *lineEdit) wordLeft() int {
	i := e.cursor
	for i > 0 && unicode.IsSpace(e.text[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.text[i-1]) {
		i--
	}
	return i
}

func (e *lineEdit) wordRight() int {
	i := e.cursor
	for i < len(e.text) && unicode.IsSpace(e.text[i]) {
		i++
	}
	for i < len(e.text) && !unicode.IsSpace(e.text[i]) {
		i++
	}
	return i
}

// browse goes back through earlier requests, or forward again to the draft.
func (e *lineEdit) browse(step int) {
	to := e.recall + step
	if to < 0 || to > len(e.history) {
		return
	}
	if e.recall == 0 {
		e.draft = e.text
	}
	e.recall = to
	if to == 0 {
		e.text = e.draft
	} else {
		e.text = []rune(e.history[len(e.history)-to])
	}
	e.cursor = len(e.text)
}

// draw shows the part of the text around the cursor, behind the prompt.
func (e *lineEdit) draw() {
	room := max(e.columns-e.promptWidth-1, 10)
	start, before := e.cursor, 0
	for start > 0 && before+runeWidth(e.text[start-1]) <= room {
		start--
		before += runeWidth(e.text[start])
	}
	end, width := e.cursor, before
	for end < len(e.text) && width+runeWidth(e.text[end]) <= room {
		width += runeWidth(e.text[end])
		end++
	}
	shown := strings.NewReplacer("\n", "↵", "\t", " ").Replace(string(e.text[start:end]))
	fmt.Fprint(e.out, toColumn(e.promptWidth), "\x1b[K", shown, toColumn(e.promptWidth+before))
}

// toColumn moves the cursor within the current row.
func toColumn(n int) string {
	if n == 0 {
		return "\r"
	}
	return fmt.Sprintf("\r\x1b[%dC", n)
}
