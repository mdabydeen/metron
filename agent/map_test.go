package agent

// These tests use isolate rather than equipped: the shimmed git lists no files,
// while with no git at all the map falls back to walking the tree.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func TestRepoMapIsInjectedWhenBudgeted(t *testing.T) {
	dir := isolate(t)
	if err := os.WriteFile(filepath.Join(dir, "widget.go"),
		[]byte("package main\n\nfunc MakeWidget() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.RepoMapTokens = 400

	a := New(&fakeChatter{}, opts)

	if len(a.messages) != 2 {
		t.Fatalf("seed = %d messages, want the prompt and the map", len(a.messages))
	}
	if !strings.Contains(a.messages[1].Content, "widget.go") {
		t.Fatalf("map = %q, want the project's files", a.messages[1].Content)
	}
	// The map is orientation, not a substitute for reading: saying so is what
	// stops the model treating it as the file contents.
	if !strings.Contains(a.messages[1].Content, "not a substitute") {
		t.Fatalf("map = %q, want it framed as orientation", a.messages[1].Content)
	}
}

func TestRepoMapIsOffByDefault(t *testing.T) {
	equipped(t)

	a := New(&fakeChatter{}, DefaultOptions())

	// It costs tokens on every request of the session, so it stays off until
	// an operator asks for it.
	if len(a.messages) != 1 {
		t.Fatalf("seed = %d messages, want only the system prompt", len(a.messages))
	}
}

func TestResetRebuildsTheRepoMap(t *testing.T) {
	dir := isolate(t)
	if err := os.WriteFile(filepath.Join(dir, "one.go"),
		[]byte("package main\n\nfunc One() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.RepoMapTokens = 400
	a := New(&fakeChatter{}, opts)

	// A file appears after the session started.
	if err := os.WriteFile(filepath.Join(dir, "two.go"),
		[]byte("package main\n\nfunc Two() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Reset()

	// The map is rebuilt against the tree as it is now, which is the point of
	// keeping it out of the system prompt.
	if !strings.Contains(a.messages[1].Content, "two.go") {
		t.Fatalf("map = %q, want it rebuilt on reset", a.messages[1].Content)
	}
}

func TestTrimHistoryKeepsTheRepoMap(t *testing.T) {
	dir := isolate(t)
	if err := os.WriteFile(filepath.Join(dir, "widget.go"),
		[]byte("package main\n\nfunc MakeWidget() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.RepoMapTokens = 400
	opts.MaxHistoryMessages = 2
	a := New(&fakeChatter{}, opts)
	for i := 0; i < 10; i++ {
		a.messages = append(a.messages, llm.Message{Role: "user", Content: strconv.Itoa(i)})
	}

	a.trimHistory()

	// The map is structural, not conversational: trimming it away would leave
	// the model without the orientation it was given and no way to ask for it.
	if !strings.Contains(a.messages[1].Content, "widget.go") {
		t.Fatalf("history = %+v, want the repo map kept", a.messages)
	}
	if a.messages[0].Role != "system" {
		t.Fatalf("history[0] = %+v, want the system prompt kept", a.messages[0])
	}
}

func TestRepoMapHidesCredentialFilesByDefault(t *testing.T) {
	dir := isolate(t)
	for _, name := range []string{".env", "widget.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts := DefaultOptions()
	opts.RepoMapTokens = 400

	a := New(&fakeChatter{}, opts)

	if len(a.messages) != 2 || strings.Contains(a.messages[1].Content, ".env") {
		t.Fatalf("seed = %+v, want a map without .env", a.messages)
	}
}

func TestRefreshMapKeepsTheConversation(t *testing.T) {
	dir := isolate(t)
	opts := DefaultOptions()
	opts.RepoMapTokens = 400
	a := New(&fakeChatter{}, opts) // an empty project, so there is no map yet
	a.messages = append(a.messages, llm.Message{Role: "user", Content: "keep me"})
	if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := a.RefreshMap(); !strings.Contains(got, "refreshed") {
		t.Fatalf("RefreshMap() = %q", got)
	}

	if len(a.messages) != 3 || !strings.Contains(a.messages[1].Content, "new.go") || a.messages[2].Content != "keep me" {
		t.Fatalf("history = %+v, want the prompt, the new map and the conversation", a.messages)
	}
}

func TestRefreshMapSaysWhenTheMapIsOff(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	if got := a.RefreshMap(); !strings.Contains(got, "repo_map_tokens") {
		t.Fatalf("RefreshMap() = %q, want it to name the setting", got)
	}
}
