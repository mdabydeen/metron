package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// fakeConversation is a fakeStepper that remembers what was said.
type fakeConversation struct {
	fakeStepper
	messages []llm.Message
	plan     bool
}

func (f *fakeConversation) Messages() []llm.Message     { return f.messages }
func (f *fakeConversation) Restore(saved []llm.Message) { f.messages = saved }

func testRecorder(t *testing.T, root string, save bool) (*recorder, *fakeConversation, *strings.Builder) {
	t.Helper()
	cfg := config.Defaults()
	cfg.SaveSessions = save
	bot := &fakeConversation{messages: []llm.Message{{Role: "user", Content: "remember me"}}}
	var errOut strings.Builder
	return newRecorder(bot, root, cfg, &errOut), bot, &errOut
}

// repl runs one REPL command and returns what it printed.
func repl(r *recorder, input string) string {
	var out strings.Builder
	command(&out, input, config.Defaults(), "", tools.Env{}, r)
	return out.String()
}

func savedSessions(t *testing.T, r *recorder) int {
	t.Helper()
	ids, err := r.store.List()
	if err != nil {
		t.Fatal(err)
	}
	return len(ids)
}

func TestTurnsAreSavedOnlyWhenTurnedOn(t *testing.T) {
	for _, save := range []bool{false, true} {
		r, _, _ := testRecorder(t, t.TempDir(), save)
		for range 2 {
			if _, err := r.Step(t.Context(), "hi"); err != nil {
				t.Fatal(err)
			}
		}
		if got := savedSessions(t, r); (got == 1) != save {
			t.Errorf("save_sessions %v: %d sessions on disk", save, got)
		}
	}
}

func TestAFailedTurnIsStillSaved(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), true)
	bot.err = errors.New("model crashed")
	if _, err := r.Step(t.Context(), "hi"); err == nil {
		t.Fatal("Step() hid the model's error")
	}
	if savedSessions(t, r) != 1 {
		t.Fatal("the conversation was not saved")
	}
}

func TestAFailingSaveWarnsOnceAndDoesNotStopTheTurn(t *testing.T) {
	r, _, errOut := testRecorder(t, filepath.Join(t.TempDir(), "missing"), true)
	for range 2 {
		if _, err := r.Step(t.Context(), "hi"); err != nil {
			t.Fatalf("Step() = %v, want the turn to succeed", err)
		}
	}
	if got := strings.Count(errOut.String(), "session not saved"); got != 1 {
		t.Fatalf("warned %d times, want once", got)
	}
}

func TestResetStartsANewSession(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), true)
	_, _ = r.Step(t.Context(), "one")
	r.Reset()
	_, _ = r.Step(t.Context(), "two")
	if bot.resets != 1 || savedSessions(t, r) != 2 {
		t.Fatalf("resets = %d, sessions = %d; want the earlier session kept", bot.resets, savedSessions(t, r))
	}
}

func TestResumeContinuesTheSameSession(t *testing.T) {
	root := t.TempDir()
	first, _, _ := testRecorder(t, root, true)
	_, _ = first.Step(t.Context(), "hi")

	for _, f := range []flags{{resume: first.id}, {resumeLast: true}} {
		r, bot, _ := testRecorder(t, root, true)
		bot.messages = nil
		var out strings.Builder
		if err := r.resume(&out, f); err != nil {
			t.Fatal(err)
		}
		if r.id != first.id || len(bot.messages) != 1 || bot.messages[0].Content != "remember me" {
			t.Fatalf("resumed %q with %+v", r.id, bot.messages)
		}
	}
}

func TestResumeWarnsWhenTheCodeHasMoved(t *testing.T) {
	root := t.TempDir()
	r, _, _ := testRecorder(t, root, true)
	_, _ = r.Step(t.Context(), "hi")
	// Pretend it was recorded at a commit; the directory is not a repository.
	path := r.store.Path(r.id)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(data), `"model":`, `"git_head":"abc","model":`, 1)
	if err := os.WriteFile(path, []byte(moved), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := r.resume(&out, flags{resumeLast: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "code that has changed") {
		t.Fatalf("output = %q, want a warning", out.String())
	}
}

func TestResumeReportsWhatItCannotFind(t *testing.T) {
	root := t.TempDir()
	r, _, _ := testRecorder(t, root, false)
	if err := r.resume(&strings.Builder{}, flags{}); err != nil {
		t.Fatalf("resume() without flags = %v", err)
	}
	for _, f := range []flags{{resume: "../../etc/passwd"}, {resumeLast: true}} {
		if err := r.resume(&strings.Builder{}, f); err == nil {
			t.Errorf("resume(%+v) = nil error", f)
		}
	}
	// A store that cannot be read is an error, not an empty list.
	if err := os.WriteFile(filepath.Join(root, ".metron"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.resume(&strings.Builder{}, flags{resumeLast: true}); err == nil {
		t.Error("resume() hid an unreadable store")
	}
	if got := repl(r, "/sessions"); !strings.Contains(got, "Error") {
		t.Errorf("/sessions = %q, want the error shown", got)
	}
}

func TestSessionCommands(t *testing.T) {
	r, _, _ := testRecorder(t, t.TempDir(), true)
	for _, step := range []struct{ input, want string }{
		{"/sessions", "No saved sessions"},
		{"/save", "--resume " + r.id},
		{"/sessions", "* " + r.id},
		{"/prune-sessions", "Deleted 0"},
		{"/delete-session nonsense", "Error"},
		{"/delete-session " + r.id, "no longer saved automatically"},
		{"/nonsense", "Unknown command"},
	} {
		if got := repl(r, step.input); !strings.Contains(got, step.want) {
			t.Errorf("%s = %q, want %q", step.input, got, step.want)
		}
	}
	_, _ = r.Step(t.Context(), "hi")
	if savedSessions(t, r) != 0 {
		t.Error("a deleted session was written again")
	}
}

func TestRunMainStopsWhenItCannotResume(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("METRON_CONFIG_DIR", t.TempDir())
	var out, errOut strings.Builder
	code := runMain([]string{"-p", "hi", "--resume-last"}, strings.NewReader(""), &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "cannot resume") || out.Len() != 0 {
		t.Fatalf("runMain() = %d, out %q, err %q", code, out.String(), errOut.String())
	}
}
