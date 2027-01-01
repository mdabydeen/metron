package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/tools"
)

// result is what --json prints.
type result struct {
	OK     bool   `json:"ok"`
	Answer string `json:"answer"`
	Error  string `json:"error,omitempty"`
	agent.Report
	Diagnostics     []diagnostic `json:"diagnostics"`
	PromptTokens    int          `json:"prompt_tokens"`
	GeneratedTokens int          `json:"generated_tokens"`
}

// oneShotJSON runs a single request and prints the result as one JSON object, or
// with --events as the last of a series of JSON lines. A request that fails
// still prints one.
func oneShotJSON(ctx context.Context, out, errOut io.Writer, env tools.Env, bot *recorder, f flags) int {
	for _, w := range env.Preflight() {
		fmt.Fprintf(errOut, "warning: %s\n", w)
	}
	answer, err := step(ctx, bot, f.prompt)
	usage, _ := bot.LastUsage()
	res := result{
		OK: err == nil, Answer: answer, Report: bot.Report(),
		Diagnostics:  diagnosticsIn(env, bot.Report()),
		PromptTokens: usage.PromptTokens, GeneratedTokens: usage.GenTokens,
	}
	code := 0
	if err != nil {
		res.Error, code = err.Error(), 1
	}
	if f.events {
		emit(out, "result", res)
		return code
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(res)
	return code
}

// emit prints one --events line.
func emit(out io.Writer, kind string, data any) {
	_ = json.NewEncoder(out).Encode(map[string]any{"type": kind, "data": data})
}
