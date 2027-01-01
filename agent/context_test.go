package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

// slice is a view_slice result of about n bytes.
func slice(name string, n int) llm.Message {
	return llm.Message{Role: "tool", ToolName: "view_slice",
		Content: name + ":1-9\n    1 | " + strings.Repeat("x", n)}
}

// windowed builds an agent whose next request may be about room tokens larger
// than an empty conversation.
func windowed(t *testing.T, fake *fakeChatter, room int) *Agent {
	t.Helper()
	isolate(t)
	a := New(fake, DefaultOptions())
	a.opts.ContextWindow = a.estimateTokens() + room
	return a
}

func TestOversizedRequestStopsBeforeTheModelIsCalled(t *testing.T) {
	fake := &fakeChatter{}
	a := windowed(t, fake, 100)

	_, err := a.Step(context.Background(), strings.Repeat("x", 4000))

	if err == nil || !strings.Contains(err.Error(), "raise num_ctx") || fake.calls != 0 {
		t.Fatalf("Step() error = %v after %d calls, want it stopped first", err, fake.calls)
	}
}

func TestOldConversationIsDroppedToFitTheWindow(t *testing.T) {
	fake := &fakeChatter{}
	a := windowed(t, fake, 100)
	a.messages = append(a.messages,
		llm.Message{Role: "user", Content: strings.Repeat("old", 2000)},
		llm.Message{Role: "assistant", Content: "answer"})

	if _, err := a.Step(context.Background(), "current request"); err != nil {
		t.Fatal(err)
	}

	sent := fake.seen[0]
	if len(sent) != 3 || !strings.Contains(sent[1].Content, "2 earlier messages") || sent[2].Content != "current request" {
		t.Fatalf("sent %+v, want the prompt, a note and the request", sent)
	}
}

func TestUsedSlicesGoBeforeConversation(t *testing.T) {
	a := windowed(t, &fakeChatter{}, 300)
	a.messages = append(a.messages, llm.Message{Role: "user", Content: "earlier"}, llm.Message{Role: "assistant", Content: "answer"})
	a.requestStart = len(a.messages)
	a.messages = append(a.messages,
		llm.Message{Role: "user", Content: "now"},
		toolCall("view_slice", nil), slice("used.go", 4000),
		toolCall("view_slice", nil), slice("unread.go", 500))

	if err := a.makeRoom(); err != nil {
		t.Fatal(err)
	}

	if a.messages[1].Content != "earlier" {
		t.Error("conversation was dropped although redacting a slice was enough")
	}
	if got := a.messages[5].Content; got != "[used.go:1-9 redacted to save context]" {
		t.Errorf("used slice = %q, want it redacted by name", got)
	}
	if !strings.Contains(a.messages[7].Content, "xxx") {
		t.Error("a slice the model has not seen was redacted")
	}
}

func TestTurnBudgetStopsARunawayTurn(t *testing.T) {
	isolate(t)
	// The server reports no counts, so the limit has to hold on estimates.
	fake := &fakeChatter{replies: []llm.Message{toolCall("unknown", nil)}}
	a := New(fake, DefaultOptions())
	a.SetTokenBudget(a.estimateTokens() * 4)

	_, err := a.Step(context.Background(), "go")

	if err == nil || !strings.Contains(err.Error(), "raise max_prompt_tokens") {
		t.Fatalf("Step() error = %v, want the budget to stop it", err)
	}
	if fake.calls < 1 || fake.calls > 4 {
		t.Fatalf("model calls = %d, want the limit to hold", fake.calls)
	}
}

func TestEachTurnGetsAFreshBudget(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	a.SetTokenBudget(a.estimateTokens() + 200)
	for range 3 {
		if _, err := a.Step(context.Background(), "hi"); err != nil {
			t.Fatalf("Step() error = %v, want spending reset between turns", err)
		}
	}
}

func TestOutputReserveIsAtMostHalfTheWindow(t *testing.T) {
	a := &Agent{opts: Options{ContextWindow: 4096, ReservedOutputTokens: 4096}}
	if room, _ := a.promptRoom(); room != 2048 {
		t.Fatalf("promptRoom() = %d, want half the window", room)
	}
	a.opts.ReservedOutputTokens = 1000
	if room, _ := a.promptRoom(); room != 3096 {
		t.Fatalf("promptRoom() = %d, want the window less the reserve", room)
	}
}

func TestEstimateFollowsReportedCounts(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	before := a.estimateTokens()

	a.calibrate(3000, 1500)
	first := a.estimateTokens()
	a.calibrate(3000, 1000)

	if first <= before || a.estimateTokens() >= first {
		t.Fatalf("estimates = %d, %d, %d; want them to follow the counts", before, first, a.estimateTokens())
	}
}

func TestEstimateIgnoresImplausibleCounts(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	before := a.estimateTokens()
	a.calibrate(3000, 0)
	if a.estimateTokens() != before {
		t.Fatal("a missing count changed the estimate")
	}
	for range 20 {
		a.calibrate(1_000_000, 1)
	}
	if got := a.estimateTokens(); got < before/3 {
		t.Fatalf("estimate = %d, want a misreporting server unable to disable the limits", got)
	}
}

func TestEstimateCountsToolCallArguments(t *testing.T) {
	a := &Agent{}
	a.messages = []llm.Message{toolCall("apply_patch", map[string]any{"patch": strings.Repeat("x", 4000)})}
	if got := a.estimateTokens(); got < 1000 {
		t.Fatalf("estimateTokens() = %d, want the patch counted", got)
	}
}

func TestDroppedMessagesAreCountedInOneNote(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	a.opts.MaxHistoryMessages = 2
	for range 3 {
		if _, err := a.Step(context.Background(), "hi"); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.messages) != 4 || !strings.Contains(a.messages[1].Content, "4 earlier messages") {
		t.Fatalf("history = %+v, want one note counting 4 messages", a.messages)
	}
	a.Reset()
	if _, err := a.Step(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if len(a.messages) != 3 {
		t.Fatalf("history = %+v, want no note after a reset", a.messages)
	}
}

func TestAFailedTurnStillRedactsItsSlices(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{err: context.Canceled}, DefaultOptions())
	a.messages = append(a.messages, slice("big.go", 1000))

	if _, err := a.Step(context.Background(), "go"); err == nil {
		t.Fatal("Step() = nil error, want the provider error")
	}
	if !strings.Contains(a.messages[1].Content, "redacted") {
		t.Fatal("a failed turn left a raw slice in the history")
	}
}

func TestTokenBudgetReportsTheLimitAndTheNextCost(t *testing.T) {
	isolate(t)
	a := New(&fakeChatter{}, DefaultOptions())
	a.SetTokenBudget(900)
	if limit, next := a.TokenBudget(); limit != 900 || next <= 0 {
		t.Fatalf("TokenBudget() = %d, %d", limit, next)
	}
}
