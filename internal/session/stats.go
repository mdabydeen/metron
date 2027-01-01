package session

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"time"
)

// statsFile holds one JSON line per request, next to the saved sessions.
const statsFile = "stats.ndjson"

// maxLogBytes bounds that file, which is some 7,000 requests. Past it the
// older half is dropped.
const maxLogBytes = 1 << 20

// Run is what one request cost and how it ended. It never holds a prompt, a
// path, an endpoint or anything the model said.
type Run struct {
	Started         time.Time `json:"started"`
	Model           string    `json:"model"`
	Ms              int64     `json:"ms"`
	PromptTokens    int       `json:"prompt_tokens"`
	GeneratedTokens int       `json:"generated_tokens"`
	OK              bool      `json:"ok"`
	Checks          string    `json:"checks,omitempty"` // passed or failed; empty if none ran
}

// RecordRun adds one request to the statistics.
func (s Store) RecordRun(run Run) error { return s.appendLine(statsFile, run) }

// appendLine adds v to the named file as a line of JSON.
func (s Store) appendLine(name string, v any) error {
	root, err := s.openStore(true)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data, err := readLog(root, name)
	if err != nil {
		return err
	}
	if len(data) > maxLogBytes {
		data = data[len(data)/2:]
		if err := atomicSave(root, name, data[bytes.IndexByte(data, '\n')+1:]); err != nil {
			return err
		}
	}
	// One short append, so sessions that finish together do not lose each other's.
	f, err := root.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(append(line, '\n'))
	return err
}

// readLog returns the file's contents, or nothing if there is none yet.
func readLog(root *os.Root, name string) ([]byte, error) {
	if err := regularFile(root, name); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, 2*maxLogBytes))
}

// Runs returns the recorded requests, oldest first. A line cut short by a crash
// is skipped.
func (s Store) Runs() ([]Run, error) {
	data, err := s.readLines(statsFile)
	if err != nil {
		return nil, err
	}
	var runs []Run
	for line := range bytes.Lines(data) {
		var run Run
		if json.Unmarshal(line, &run) == nil {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// ClearRuns deletes the statistics.
func (s Store) ClearRuns() error { return s.removeLines(statsFile) }

// removeLines deletes the named file, if there is one.
func (s Store) removeLines(name string) error {
	root, err := s.openStore(false)
	if err == nil {
		defer func() { _ = root.Close() }()
		err = root.Remove(name)
	}
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("clear %s: %w", name, err)
	}
	return nil
}

// Summary totals the requests made to one model.
type Summary struct {
	Model                                    string
	Requests, OK, ChecksPassed, ChecksFailed int
	PromptTokens, GeneratedTokens            int
	Median                                   time.Duration
}

// Summarize groups runs by model, in name order.
func Summarize(runs []Run) []Summary {
	byModel := map[string][]Run{}
	for _, run := range runs {
		byModel[run.Model] = append(byModel[run.Model], run)
	}
	out := make([]Summary, 0, len(byModel))
	for model, runs := range byModel {
		sum := Summary{Model: model, Requests: len(runs)}
		for _, run := range runs {
			if run.OK {
				sum.OK++
			}
			switch run.Checks {
			case "passed":
				sum.ChecksPassed++
			case "failed":
				sum.ChecksFailed++
			}
			sum.PromptTokens += run.PromptTokens
			sum.GeneratedTokens += run.GeneratedTokens
		}
		slices.SortFunc(runs, func(a, b Run) int { return cmp.Compare(a.Ms, b.Ms) })
		mid := (runs[(len(runs)-1)/2].Ms + runs[len(runs)/2].Ms) / 2
		sum.Median = time.Duration(mid) * time.Millisecond
		out = append(out, sum)
	}
	slices.SortFunc(out, func(a, b Summary) int { return cmp.Compare(a.Model, b.Model) })
	return out
}
