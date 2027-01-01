package main

import (
	"fmt"
	"io"
	"time"

	"github.com/mdabydeen/metron/internal/session"
)

// recordRun adds the request that just ended to the statistics.
func (r *recorder) recordRun(started time.Time, stepErr error) error {
	usage, _ := r.LastUsage()
	run := session.Run{
		Started: started.UTC(), Model: r.model, Ms: time.Since(started).Milliseconds(),
		PromptTokens: usage.PromptTokens, GeneratedTokens: usage.GenTokens, OK: stepErr == nil,
	}
	for _, check := range r.Report().Checks {
		if check.Status == "failed" {
			run.Checks = "failed"
			break
		}
		if check.Status == "passed" {
			run.Checks = "passed"
		}
	}
	return r.store.RecordRun(run)
}

// showStats prints the totals for each model.
func (r *recorder) showStats(out io.Writer) error {
	runs, err := r.store.Runs()
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		fmt.Fprintln(out, "No statistics yet. Set save_stats to true in your own config to collect them.")
		return nil
	}
	for _, s := range session.Summarize(runs) {
		fmt.Fprintf(out, "%s: %d requests, %d completed, checks %d passed / %d failed, %d prompt / %d generated tokens, median %s\n",
			s.Model, s.Requests, s.OK, s.ChecksPassed, s.ChecksFailed, s.PromptTokens, s.GeneratedTokens, s.Median.Round(100*time.Millisecond))
	}
	return nil
}
