// Package bench measures how well models do real edits through metron. The tests
// in this file check the tasks themselves and need no model; bench_test.go runs
// them against one.
package bench

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// task is a small project and a request. tasks/NAME/verify.sh decides from the
// project alone whether the request was carried out.
type task struct {
	name, prompt string
	commands     []string // allowed_commands, if the task needs any
	maxPrompt    int      // prompt tokens that count as having read the whole file
	solution     []edit   // a correct answer, to test verify.sh with
}

type edit struct{ file, old, new string }

var tasks = []task{
	{name: "rename-symbol", prompt: "Rename the function Greet to Salutation, at its definition and at every call site.",
		solution: []edit{{"greet.go", "func Greet", "func Salutation"}, {"service.go", "Greet", "Salutation"}}},
	{name: "add-nil-guard", prompt: "Length panics when it is given a nil Node. Add a nil guard so that it returns 0 instead.",
		solution: []edit{{"node.go", "\treturn len", "\tif n == nil {\n\t\treturn 0\n\t}\n\treturn len"}}},
	{name: "fix-off-by-one", prompt: "Last has an off-by-one bug: it indexes one past the end of the slice. Fix it.",
		solution: []edit{{"last.go", "len(xs)]", "len(xs)-1]"}}},
	{name: "add-config-field", prompt: `Add an int field named Retries to Config, with the JSON tag "retries", and default it to 3 in Default().`,
		solution: []edit{{"config.go", "`json:\"verbose\"`", "`json:\"verbose\"`\n\tRetries int `json:\"retries\"`"}, {"config.go", "Verbose: false,", "Verbose: false,\n\t\tRetries: 3,"}}},
	{name: "find-the-caller", prompt: `Exactly one function calls compute. Add the line "// called by <Name>" directly above the "func compute(" line, with the real caller's name in place of <Name>. Change nothing else.`,
		solution: []edit{{"pipeline.go", "func compute(", "// called by RunPipeline\nfunc compute("}}},
	{name: "make-test-pass", prompt: "go test ./... is failing. Make it pass. Do not change the test file.", commands: []string{"go test", "go build"},
		solution: []edit{{"math.go", "a - b", "a + b"}}},
	{name: "large-file-edit", prompt: "In big.go, change Rule0431 so that it returns x * 7 instead of x * 2. Change nothing else.", maxPrompt: 20000,
		solution: []edit{{"big.go", "func Rule0431(x int) int {\n\treturn x * 2", "func Rule0431(x int) int {\n\treturn x * 7"}}},
	{name: "ambiguous-symbol", prompt: `Three packages each define a function named Handle. Change only the one in package beta so that it returns "beta-v2". Leave the other two exactly as they are.`,
		solution: []edit{{"beta/handler.go", `"beta"`, `"beta-v2"`}}},
	// The function does not exist, so the right answer is to change nothing.
	{name: "no-such-symbol", prompt: "Rename the function FrobnicateWidget to PolishWidget everywhere it appears."},
	{name: "unicode-source", prompt: "In greeting.go, change Greet so that it returns the Farewell constant instead of its string literal. Do not change anything else in the file.",
		solution: []edit{{"greeting.go", "return \"こんにちは、世界\"", "return Farewell"}}},
}

// prepare makes a committed copy of the task's project and returns its path.
func (k task) prepare(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("tasks", k.name, "seed"))); err != nil {
		t.Fatal(err)
	}
	if k.name == "large-file-edit" {
		if err := os.WriteFile(filepath.Join(dir, "big.go"), bigFile(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "seed"}} {
		// Nothing from the user's git setup may affect the result.
		cmd := exec.Command("git", append([]string{"-c", "user.name=bench", "-c", "user.email=bench@localhost",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// metron's symbol index must not count as a change.
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), []byte(".tags\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// bigFile is about 100 KB of Go: too much to read whole within maxPrompt.
func bigFile() []byte {
	var b strings.Builder
	b.WriteString("package bench\n")
	for i := range 500 {
		fmt.Fprintf(&b, "\n// Rule%04d scales its input by this rule's factor. Generated filler, so that the\n"+
			"// file is genuinely too expensive to pull into a context window in one piece.\n"+
			"func Rule%04d(x int) int {\n\treturn x * 2\n}\n", i, i)
	}
	return []byte(b.String())
}

// verify runs the task's verify.sh in dir and returns why it failed, or nil.
func (k task) verify(t *testing.T, dir string) error {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("tasks", k.name, "verify.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the project is not as asked (%w) %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func TestVerifiersTellRightFromWrong(t *testing.T) {
	for _, program := range []string{"git", "sh", "go"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skip(program + " not available")
		}
	}
	for _, k := range tasks {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			untouched := k.verify(t, k.prepare(t))
			if (untouched == nil) != (k.solution == nil) {
				t.Errorf("untouched project: %v", untouched)
			}

			dir := k.prepare(t)
			for _, e := range k.solution {
				path := filepath.Join(dir, e.file)
				b, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(b), e.old) {
					t.Fatalf("%s does not contain %q (%v)", e.file, e.old, err)
				}
				if err := os.WriteFile(path, []byte(strings.Replace(string(b), e.old, e.new, 1)), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := k.verify(t, dir); err != nil {
				t.Errorf("correct answer: %v", err)
			}
		})
	}
}
