package agent

import (
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func view(path string) llm.Message {
	return toolCall("view_slice", map[string]any{"path": path, "start": 1, "end": 2})
}

func TestAModelThatRepeatsItselfIsStopped(t *testing.T) {
	failing := edit("not there", "x")
	for name, tc := range map[string]struct {
		limit   int
		replies []llm.Message
		calls   int
		wantErr string
	}{
		"same call":          {3, []llm.Message{view("gone.txt")}, 3, "view_slice"},
		"two calls in turn":  {3, []llm.Message{failing, view("gone.txt"), failing, view("gone.txt"), failing}, 5, "edit_file"},
		"different calls":    {3, []llm.Message{view("a"), view("b"), view("c"), view("d"), answer("done")}, 5, ""},
		"an edit in between": {2, []llm.Message{view("gone.txt"), edit("", "good\n"), view("gone.txt"), answer("done")}, 4, ""},
		"turned off":         {0, []llm.Message{view("gone.txt")}, 10, "max turns"},
	} {
		t.Run(name, func(t *testing.T) {
			a, fake, _ := checkedAgent(t, 0, tc.replies...)
			a.opts.MaxRepeatedCalls = tc.limit
			_, err := a.Step(t.Context(), "go")
			if fake.calls != tc.calls {
				t.Errorf("%d model calls, want %d", fake.calls, tc.calls)
			}
			if (err == nil) != (tc.wantErr == "") || err != nil && !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Step() error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestStoppingARepeatLeavesEveryCallAnswered(t *testing.T) {
	both := view("gone.txt")
	both.ToolCalls = append(both.ToolCalls, view("other.txt").ToolCalls...)
	a, _, _ := checkedAgent(t, 0, both)
	a.opts.MaxRepeatedCalls = 2
	if _, err := a.Step(t.Context(), "go"); err == nil {
		t.Fatal("Step() = nil error")
	}
	results := 0
	for _, m := range a.messages {
		if m.Role == "tool" {
			results++
		}
	}
	if results != 4 {
		t.Fatalf("%d results for 4 calls; the next request would be malformed", results)
	}
}
