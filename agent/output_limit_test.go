package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDispatchBoundsEveryToolResult(t *testing.T) {
	dir := equipped(t)
	content := strings.Repeat(strings.Repeat("x", 80)+"\n", 100)
	if err := os.WriteFile(filepath.Join(dir, "wide.go"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.Env.Budgets.MaxToolOutputBytes = 300
	a := New(&fakeChatter{}, opts)

	got := a.dispatch(context.Background(),
		toolCall("view_slice", map[string]any{"path": "wide.go", "start": 1.0, "end": 100.0}).ToolCalls[0])

	if len(got) > 300 || !strings.Contains(got, "[output truncated]") {
		t.Fatalf("dispatch() returned %d bytes, want at most 300 with a marker", len(got))
	}
}
