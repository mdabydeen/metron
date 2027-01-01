package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/internal/session"
	"github.com/mdabydeen/metron/llm"
)

// conversation is an agent whose history can be saved and restored.
type conversation interface {
	stepper
	Messages() []llm.Message
	Restore(messages []llm.Message)
	Report() agent.Report
	SetPlanMode(on bool)
	PlanMode() bool
	SetModel(client agent.Chatter, contextWindow, reservedOutput int)
}

// recorder is the agent with saving added. It saves after every turn rather than
// on exit, because the session people most want back is the one that crashed.
type recorder struct {
	conversation
	store   session.Store
	model   string
	enabled bool
	stats   bool
	errOut  io.Writer

	id      string
	started time.Time
	warned  bool // a failing save is reported once, not on every turn

	statsWarned bool
	term        *console // nil if input is not typed at a terminal
}

func newRecorder(bot conversation, root string, cfg config.Config, errOut io.Writer) *recorder {
	r := &recorder{
		conversation: bot,
		store: session.Store{
			Root:        root,
			MaxBytes:    cfg.SessionMaxBytes,
			MaxSessions: cfg.SessionMaxCount,
			MaxAge:      time.Duration(cfg.SessionMaxAgeDays) * 24 * time.Hour,
		},
		model:   cfg.Model,
		enabled: cfg.SaveSessions,
		stats:   cfg.SaveStats,
		errOut:  errOut,
	}
	r.begin()
	return r
}

// begin gives the conversation from here on its own file.
func (r *recorder) begin() {
	r.started = time.Now()
	r.id = session.NewID(r.started)
}

// Step runs a turn and saves the conversation, also when the turn failed. A
// failed save never ends the conversation.
func (r *recorder) Step(ctx context.Context, prompt string) (string, error) {
	started := time.Now()
	answer, err := r.conversation.Step(ctx, prompt)
	if r.stats {
		if statsErr := r.recordRun(started, err); statsErr != nil && !r.statsWarned {
			r.statsWarned = true
			fmt.Fprintf(r.errOut, "\033[33mwarning: statistics not saved: %v\033[0m\n", statsErr)
		}
	}
	if r.enabled {
		if saveErr := r.save(); saveErr != nil && !r.warned {
			r.warned = true
			fmt.Fprintf(r.errOut, "\033[33mwarning: session not saved: %v\033[0m\n", saveErr)
		}
	}
	return answer, err
}

// Reset starts a new session, so the saved one keeps what was said before.
func (r *recorder) Reset() {
	r.conversation.Reset()
	r.begin()
}

func (r *recorder) save() error {
	head, dirty := session.Head(r.store.Root)
	return r.store.Save(session.Meta{
		ID: r.id, Started: r.started.UTC(), Model: r.model, GitHead: head, Dirty: dirty,
	}, r.Messages())
}

// resume continues the session the flags name, if any.
func (r *recorder) resume(out io.Writer, f flags) error {
	id := f.resume
	if f.resumeLast {
		latest, err := r.store.Latest()
		if err != nil {
			return err
		}
		if latest == "" {
			return errors.New("no saved session to resume")
		}
		id = latest
	}
	if id == "" {
		return nil
	}
	meta, messages, err := r.store.Load(id)
	if err != nil {
		return err
	}
	r.Restore(messages)
	r.id, r.started = meta.ID, meta.Started
	fmt.Fprintf(out, "Resumed session %s.\n", meta.ID)
	if drift := session.DriftWarning(meta, r.store.Root); drift != "" {
		fmt.Fprintf(out, "\033[33mwarning: %s; the conversation may refer to code that has changed\033[0m\n", drift)
	}
	return nil
}

// sessionCommand handles the session commands. It reports whether input was one.
func (r *recorder) sessionCommand(out io.Writer, input string) bool {
	name, arg, _ := strings.Cut(input, " ")
	var err error
	switch name {
	case "/save":
		if err = r.save(); err == nil {
			fmt.Fprintf(out, "Saved. Continue it later with: metron --resume %s\n", r.id)
		}
	case "/stats":
		err = r.showStats(out)
	case "/clear-stats":
		if err = r.store.ClearRuns(); err == nil {
			fmt.Fprintln(out, "Statistics cleared.")
		}
	case "/clear-input-history":
		if r.term != nil {
			r.term.history = nil
		}
		if err = r.store.ClearInputs(); err == nil {
			fmt.Fprintln(out, "Input history cleared.")
		}
	case "/sessions":
		err = r.list(out)
	case "/delete-session":
		if err = r.store.Delete(strings.TrimSpace(arg)); err == nil {
			fmt.Fprintln(out, "Session deleted.")
			if strings.TrimSpace(arg) == r.id && r.enabled {
				r.enabled = false
				fmt.Fprintln(out, "This conversation is no longer saved automatically.")
			}
		}
	case "/prune-sessions":
		var n int
		if n, err = r.store.Prune(); err == nil {
			fmt.Fprintf(out, "Deleted %d old sessions.\n", n)
		}
	default:
		return false
	}
	if err != nil {
		fmt.Fprintf(out, "\033[31mError: %v\033[0m\n", err)
	}
	return true
}

// list prints the saved sessions, newest first, marking the current one.
func (r *recorder) list(out io.Writer) error {
	ids, err := r.store.List()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		fmt.Fprintln(out, "No saved sessions.")
		return nil
	}
	for _, id := range ids {
		mark := " "
		if id == r.id {
			mark = "*"
		}
		fmt.Fprintf(out, "%s %s\n", mark, id)
	}
	fmt.Fprintln(out, "Continue one with: metron --resume <id>")
	return nil
}

// useConsole connects the terminal's input history to the store, if it is saved.
func (r *recorder) useConsole(term *console, save bool) {
	r.term = term
	if !save {
		return
	}
	history, err := r.store.Inputs()
	if err != nil {
		fmt.Fprintf(r.errOut, "\033[33mwarning: input history not used: %v\033[0m\n", err)
		return
	}
	term.history, term.remember = history, r.store.RecordInput
}
