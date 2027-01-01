package agent

import (
	"context"
	"strings"
	"testing"
)

func TestDispatchForwardsTheSearchScope(t *testing.T) {
	equipped(t)
	a := New(&fakeChatter{}, DefaultOptions())

	// A refused path proves the argument reached the tool rather than being
	// dropped, which would silently widen the search.
	got := a.dispatch(context.Background(), toolCall("search_text",
		map[string]any{"pattern": "x", "path": "../.."}).ToolCalls[0])

	if !strings.Contains(got, "Error:") {
		t.Fatalf("dispatch() = %q, want the out-of-project path refused", got)
	}
}
