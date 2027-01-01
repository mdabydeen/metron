package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/internal/session"
)

// typing returns a console on which keys are typed, and what it shows.
func typing(keys string) (*console, *strings.Builder) {
	var out strings.Builder
	return &console{
		in: bufio.NewReader(strings.NewReader(keys)), out: &out, saved: "saved",
		stty:      func(args ...string) (string, error) { return "24 80", nil },
		interrupt: func() {},
	}, &out
}

func TestOnlyATerminalGetsLineEditing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows consoles edit lines themselves")
	}
	device, err := os.OpenFile(os.DevNull, os.O_RDWR, 0) // looks like a terminal
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = device.Close() }()
	works := func(*os.File, ...string) (string, error) { return "saved\n", nil }
	t.Setenv("TERM", "xterm")
	if newConsole(strings.NewReader(""), device, works) != nil || newConsole(device, io.Discard, works) != nil {
		t.Error("line editing on something that is not a terminal")
	}
	if newConsole(device, device, runStty) != nil {
		t.Error("line editing on a device without terminal settings")
	}
	c := newConsole(device, device, works)
	if c == nil || c.saved != "saved" {
		t.Fatalf("newConsole() = %+v", c)
	}
	if got, err := c.stty("size"); got != "saved\n" || err != nil {
		t.Errorf("stty = %q, %v", got, err)
	}
	t.Setenv("TERM", "dumb")
	if newConsole(device, device, works) != nil {
		t.Error("line editing on a dumb terminal")
	}
}

func TestTheREPLRunsOnAConsole(t *testing.T) {
	c, out := typing("fix thsi\x7f\x7fis\r\x1b[A!\r\x1b[200~/exit\ntwo\x1b[201~\r\x04")
	var modes []string
	c.stty = func(args ...string) (string, error) {
		modes = append(modes, args[0])
		if args[0] == "size" {
			return "", errors.New("unknown")
		}
		return "", nil
	}
	bot := &fakeStepper{reply: "fine"}
	run(t.Context(), bufio.NewScanner(c), c, config.Defaults(), "", testEnv(t), bot, false)
	if want := []string{"fix this", "fix this!", "/exit\ntwo"}; !slices.Equal(bot.prompts, want) {
		t.Errorf("requests = %q, want %q", bot.prompts, want)
	}
	if want := slices.Repeat([]string{"-icanon", "size", "saved"}, 4); !slices.Equal(modes, want) {
		t.Errorf("terminal modes = %q, want them restored after every line", modes)
	}
	if !strings.Contains(out.String(), "\r\x1b[9C\x1b[Kfix this!") {
		t.Errorf("output = %q, want the text drawn behind the prompt", out.String())
	}
}

func TestInterruptingAQuestionIsANo(t *testing.T) {
	c, _ := typing("y\x03")
	restored, interrupted := false, false
	c.stty = func(args ...string) (string, error) { restored = args[0] == "saved"; return "24 80", nil }
	c.interrupt = func() { interrupted = restored }
	if approve(c, bufio.NewScanner(c), "patch", "diff") {
		t.Error("Ctrl-C approved the patch")
	}
	if !interrupted {
		t.Error("want the reply interrupted, once the terminal is restored")
	}
	if len(c.history) != 0 {
		t.Errorf("history = %q, want no answers in it", c.history)
	}
}

func TestInterruptSelfSendsCtrlC(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not used on Windows")
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	interruptSelf()
	select {
	case <-sigs:
	case <-time.After(10 * time.Second):
		t.Error("no interrupt arrived")
	}
}

func TestATerminalThatCannotBePreparedEndsTheInput(t *testing.T) {
	c, out := typing("hello\r")
	c.stty = func(...string) (string, error) { return "", errors.New("gone") }
	if _, err := c.Read(make([]byte, 10)); err != io.EOF || !strings.Contains(out.String(), "gone") {
		t.Errorf("Read() = %v, output %q", err, out.String())
	}
}

func TestHistoryKeepsWhatIsWorthRepeating(t *testing.T) {
	c, out := typing("")
	saves := 0
	c.remember = func(string) error { saves++; return errors.New("disk full") }
	for _, line := range []string{"a", "a", "", blockQuote, "b", "a"} {
		c.addHistory(line)
	}
	if want := []string{"a", "b", "a"}; !slices.Equal(c.history, want) {
		t.Errorf("history = %q, want %q", c.history, want)
	}
	if saves != 1 || strings.Count(out.String(), "disk full") != 1 {
		t.Errorf("%d saves, output %q, want one failure reported", saves, out.String())
	}
}

func TestInputHistoryIsSavedOnlyWhenAsked(t *testing.T) {
	store := session.Store{Root: t.TempDir()}
	if err := store.RecordInput("earlier"); err != nil {
		t.Fatal(err)
	}
	var errOut strings.Builder
	r := &recorder{store: store, errOut: &errOut}
	c, out := typing("")
	r.useConsole(c, false)
	if c.history != nil || c.remember != nil {
		t.Error("history used without the setting")
	}
	r.useConsole(c, true)
	c.addHistory("now")
	if got, err := store.Inputs(); err != nil || !slices.Equal(got, []string{"earlier", "now"}) || !slices.Equal(c.history, got) {
		t.Errorf("saved %q, %v, in use %q", got, err, c.history)
	}
	r.sessionCommand(out, "/clear-input-history")
	if got, _ := store.Inputs(); len(got)+len(c.history) != 0 || !strings.Contains(out.String(), "cleared") {
		t.Errorf("left %q and %q, output %q", got, c.history, out.String())
	}

	if err := os.Mkdir(filepath.Join(store.Root, session.Dir, "sessions", "input.ndjson"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.useConsole(c, true)
	if !strings.Contains(errOut.String(), "input history not used") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestRuneWidth(t *testing.T) {
	for text, want := range map[string]int{"abc": 3, "日本": 4, "한": 2, "ｆ": 2, "🙂": 2, "e\u0301": 1, "é": 1, "": 0} {
		if got := textWidth([]rune(text)); got != want {
			t.Errorf("textWidth(%s) = %d, want %d", fmt.Sprintf("%q", text), got, want)
		}
	}
}

func TestRunMainEditsLinesOnATerminal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows consoles edit lines themselves")
	}
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	if err := os.WriteFile(filepath.Join(bin, "stty"), []byte("#!/bin/sh\necho \"$1\" >> '"+calls+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("PATH", bin)
	t.Setenv("TERM", "xterm")
	t.Setenv("METRON_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	device, err := os.OpenFile(os.DevNull, os.O_RDWR, 0) // looks like a terminal, and is at its end
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = device.Close() }()
	if code := runMain(nil, device, device, io.Discard); code != 0 {
		t.Errorf("runMain() = %d", code)
	}
	if got, err := os.ReadFile(calls); err != nil || !strings.HasPrefix(string(got), "-g\n-icanon\nsize\n") {
		t.Errorf("stty calls = %q, %v", got, err)
	}
}
