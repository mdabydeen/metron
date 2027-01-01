package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"unicode"
)

// mainPrompt is where requests are typed. Only these go into the history; an
// answer to an approval question does not.
const mainPrompt = "metron > "

// pastedNewline stands for a line break inside one line handed to the scanner.
// Typed and pasted text has its control characters removed, so it cannot occur.
const pastedNewline = "\x1e"

// maxTyped bounds one request, in characters, to what the scanner accepts.
const maxTyped = maxInputLine / 5

// console is a terminal with line editing and history. Reading gives finished
// lines, and writing keeps track of the prompt the cursor is behind, so the rest
// of metron uses it like any other input and output.
type console struct {
	in        *bufio.Reader
	out       io.Writer
	stty      func(args ...string) (string, error)
	interrupt func()
	saved     string // the terminal's own settings

	prompt   []byte // what has been written since the last line break
	asking   bool   // the prompt is a question, not mainPrompt
	unread   []byte // the rest of a finished line
	history  []string
	remember func(string) error // saves a request; may be nil
}

// newConsole returns nil if in and out are not a terminal that can be edited on.
// Windows consoles have editing and history of their own.
func newConsole(in io.Reader, out io.Writer, stty func(*os.File, ...string) (string, error)) *console {
	tty, ok := in.(*os.File)
	if !ok || !isTerminal(tty) || runtime.GOOS == "windows" || os.Getenv("TERM") == "" || os.Getenv("TERM") == "dumb" {
		return nil
	}
	if screen, ok := out.(*os.File); !ok || !isTerminal(screen) {
		return nil
	}
	saved, err := stty(tty, "-g")
	if err != nil {
		return nil
	}
	return &console{
		in: bufio.NewReader(tty), out: out, saved: strings.TrimSpace(saved),
		stty:      func(args ...string) (string, error) { return stty(tty, args...) },
		interrupt: interruptSelf,
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// runStty changes or reads the settings of the terminal f.
func runStty(f *os.File, args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = f
	out, err := cmd.Output()
	return string(out), err
}

// interruptSelf does what the terminal does for Ctrl-C when metron is not
// reading keys itself.
func interruptSelf() {
	if self, err := os.FindProcess(os.Getpid()); err == nil {
		_ = self.Signal(os.Interrupt)
	}
}

func (c *console) Write(p []byte) (int, error) {
	if i := bytes.LastIndexByte(p, '\n'); i >= 0 {
		c.prompt = append(c.prompt[:0], p[i+1:]...)
	} else {
		c.prompt = append(c.prompt, p...)
	}
	return c.out.Write(p)
}

func (c *console) Read(p []byte) (int, error) {
	if len(c.unread) == 0 {
		line, err := c.readLine()
		if err == errInterrupted && c.asking {
			// Stops the reply this question belongs to. An empty answer is a no.
			// The terminal has its own settings back by now, in case this quits.
			c.interrupt()
			line, err = "", nil
		}
		if err != nil {
			return 0, io.EOF
		}
		c.unread = []byte(strings.ReplaceAll(line, "\n", pastedNewline) + "\n")
	}
	n := copy(p, c.unread)
	c.unread = c.unread[n:]
	return n, nil
}

var styling = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// readLine lets the operator edit one line. The terminal reports single keys only
// while it runs, so everything else sees the settings it expects.
func (c *console) readLine() (string, error) {
	if _, err := c.stty("-icanon", "-echo", "-isig", "-iexten", "min", "1", "time", "0"); err != nil {
		fmt.Fprintf(c.out, "\ncannot prepare the terminal: %v\n", err)
		return "", err
	}
	defer func() { _, _ = c.stty(c.saved) }()
	fmt.Fprint(c.out, "\x1b[?2004h") // mark pasted text, so its line breaks are not Enter
	defer fmt.Fprint(c.out, "\x1b[?2004l")

	columns, rows := 0, 0
	if size, err := c.stty("size"); err == nil {
		_, _ = fmt.Sscan(size, &rows, &columns)
	}
	if columns == 0 {
		columns = 80
	}
	prompt := styling.ReplaceAllString(string(c.prompt), "")
	e := &lineEdit{in: c.in, out: c.out, promptWidth: textWidth([]rune(prompt)), columns: columns}
	c.asking = prompt != mainPrompt
	if !c.asking {
		e.history = c.history
	}
	err := e.run()
	c.prompt = c.prompt[:0]
	fmt.Fprint(c.out, "\n")
	if err != nil {
		return "", err
	}
	line := string(e.text)
	if !c.asking {
		c.addHistory(strings.TrimSpace(line))
	}
	return line, nil
}

// addHistory keeps a request for the up arrow. Repeats and the opening of a
// quoted block are not worth keeping.
func (c *console) addHistory(line string) {
	if line == "" || strings.HasPrefix(line, blockQuote) || len(c.history) > 0 && c.history[len(c.history)-1] == line {
		return
	}
	c.history = append(c.history, line)
	if c.remember == nil {
		return
	}
	if err := c.remember(line); err != nil {
		fmt.Fprintf(c.out, "\033[33mwarning: input history not saved: %v\033[0m\n", err)
		c.remember = nil // once is enough
	}
}

// runeWidth is how many columns a character takes: none for a combining mark and
// two for East Asian characters and emoji.
func runeWidth(r rune) int {
	switch {
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0xa4cf, r >= 0xac00 && r <= 0xd7a3, r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe30 && r <= 0xfe6f, r >= 0xff00 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6, r >= 0x1f300 && r <= 0x1faff, r >= 0x20000 && r <= 0x3fffd:
		return 2
	}
	return 1
}

func textWidth(text []rune) int {
	n := 0
	for _, r := range text {
		n += runeWidth(r)
	}
	return n
}
