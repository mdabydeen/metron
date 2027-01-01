//go:build bench

package bench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runLimit stops a single run that hangs.
const runLimit = 10 * time.Minute

// result is the part of metron's --json output the benchmark uses.
type result struct {
	OK              bool   `json:"ok"`
	Error           string `json:"error"`
	PromptTokens    int    `json:"prompt_tokens"`
	GeneratedTokens int    `json:"generated_tokens"`
	Tools           []struct {
		Name string `json:"name"`
	} `json:"tools"`
	seconds int
}

// setting reads a comma-separated list from the environment.
func setting(name, fallback string) []string {
	v := os.Getenv(name)
	if v == "" {
		v = fallback
	}
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
}

// TestBenchmark prints a table. A model that fails a task is a result, not a test
// failure; only a broken run fails the test.
func TestBenchmark(t *testing.T) {
	models := setting("METRON_BENCH_MODELS", "")
	if len(models) == 0 {
		t.Fatal("set METRON_BENCH_MODELS to the models to measure")
	}
	runs, err := strconv.Atoi(setting("METRON_BENCH_RUNS", "3")[0])
	if err != nil || runs < 1 {
		t.Fatal("METRON_BENCH_RUNS must be a number above zero")
	}
	only := setting("METRON_BENCH_TASKS", "")
	bin := filepath.Join(t.TempDir(), "metron")
	if out, err := exec.Command("go", "build", "-o", bin, "../cmd/metron").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}

	rows := []string{"| Model | Edit format | Map | Task | Passed | Prompt tokens | Generated | Tool calls | Seconds |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |"}
	for _, model := range models {
		for _, format := range setting("METRON_BENCH_FORMATS", "search_replace,diff") {
			for _, repoMap := range setting("METRON_BENCH_MAPS", "0") {
				for _, k := range tasks {
					if len(only) > 0 && !slices.Contains(only, k.name) {
						continue
					}
					var done []result
					passed := 0
					for range runs {
						res, err := k.run(t, bin, model, format, repoMap)
						if err == nil {
							passed++
						} else {
							t.Logf("%s, %s, %s: %v", model, format, k.name, err)
						}
						done = append(done, res)
					}
					rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s | %d of %d | %d | %d | %d | %d |", model, format, repoMap, k.name, passed, runs,
						median(done, func(r result) int { return r.PromptTokens }), median(done, func(r result) int { return r.GeneratedTokens }),
						median(done, func(r result) int { return len(r.Tools) }), median(done, func(r result) int { return r.seconds })))
				}
			}
		}
	}
	fmt.Println(strings.Join(rows, "\n"))
}

// run gives the task to metron once. The error says why it did not pass.
func (k task) run(t *testing.T, bin, model, format, repoMap string) (result, error) {
	t.Helper()
	dir := k.prepare(t)
	tokens, err := strconv.Atoi(repoMap)
	if err != nil {
		t.Fatalf("METRON_BENCH_MAPS: %v", err)
	}
	// Everything else stays at its default, since that is what people run.
	config, _ := json.Marshal(map[string]any{"model": model, "edit_format": format, "repo_map_tokens": tokens,
		"allowed_commands": append([]string{}, k.commands...)})
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, config, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), runLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--json", "--yes", "--yes-commands", "-p", k.prompt)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "METRON_CONFIG="+path, "OLLAMA_MODEL="+model)
	start := time.Now()
	out, runErr := cmd.Output()

	var res result
	if err := json.Unmarshal(out, &res); err != nil {
		var exit *exec.ExitError
		if ctx.Err() == nil && errors.As(runErr, &exit) {
			t.Fatalf("metron did not run: %v: %s", runErr, exit.Stderr)
		}
		res.seconds = int(time.Since(start).Seconds())
		return res, fmt.Errorf("no result: %w", errors.Join(runErr, ctx.Err()))
	}
	res.seconds = int(time.Since(start).Seconds())
	switch {
	case !res.OK:
		return res, errors.New(res.Error)
	case k.maxPrompt > 0 && res.PromptTokens > k.maxPrompt:
		return res, fmt.Errorf("used %d prompt tokens, over the task's limit of %d", res.PromptTokens, k.maxPrompt)
	}
	return res, k.verify(t, dir)
}

func median(results []result, of func(result) int) int {
	values := make([]int, 0, len(results))
	for _, r := range results {
		values = append(values, of(r))
	}
	slices.Sort(values)
	return values[len(values)/2]
}
