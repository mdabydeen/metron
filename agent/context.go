package agent

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/mdabydeen/metron/llm"
)

// Bytes per token. The default holds until the first reply; after that the
// server's own counts correct it. The limits keep a server that misreports its
// counts, as one that leaves out cached tokens does, from switching off the
// token limits.
const (
	defaultBytesPerToken = 4.0
	minBytesPerToken     = 1.5
	maxBytesPerToken     = 8.0
)

// requestBytes is the size of the next request: history and tool schemas.
func (a *Agent) requestBytes() int {
	messages, _ := json.Marshal(a.messages)
	schemas, _ := json.Marshal(a.schemas)
	return len(messages) + len(schemas)
}

// estimateTokens predicts what the next request will cost. It has to be an
// estimate: the server reports the real count only after the tokens are spent.
func (a *Agent) estimateTokens() int {
	ratio := a.bytesPerToken
	if ratio == 0 {
		ratio = defaultBytesPerToken
	}
	return int(math.Ceil(float64(a.requestBytes()) / ratio))
}

// calibrate moves the estimate towards a count the server reported for a request
// of the given size. One odd reply shifts it only part of the way.
func (a *Agent) calibrate(bytes, tokens int) {
	if tokens <= 0 {
		return
	}
	observed := min(max(float64(bytes)/float64(tokens), minBytesPerToken), maxBytesPerToken)
	if a.bytesPerToken == 0 {
		a.bytesPerToken = observed
		return
	}
	a.bytesPerToken = 0.7*a.bytesPerToken + 0.3*observed
}

// promptRoom is how many tokens the next request may use, and the setting that
// decides it. The output reserve is at most half the window, so a config whose
// max_output_tokens matches num_ctx still works.
func (a *Agent) promptRoom() (tokens int, setting string) {
	tokens = math.MaxInt
	if window := a.opts.ContextWindow; window > 0 {
		tokens, setting = window-min(a.opts.ReservedOutputTokens, window/2), "num_ctx"
	}
	if limit := a.opts.MaxPromptTokens; limit > 0 && limit-a.spentTokens < tokens {
		tokens, setting = limit-a.spentTokens, "max_prompt_tokens"
	}
	return tokens, setting
}

// makeRoom fits the next request into promptRoom, giving up the cheapest context
// first: file slices the model has already used and can read again, then
// everything before the current request. The request itself is never cut.
func (a *Agent) makeRoom() error {
	room, setting := a.promptRoom()
	if a.estimateTokens() <= room {
		return nil
	}
	a.redactSlices(a.lastReply())
	if a.estimateTokens() <= room {
		return nil
	}
	a.dropBefore(a.requestStart)
	if need := a.estimateTokens(); need > room {
		return fmt.Errorf("stopped: the next model call needs about %d prompt tokens and %d are left; "+
			"narrow the request or raise %s", need, max(room, 0), setting)
	}
	return nil
}

// lastReply is the index of the newest assistant message. Tool results after it
// have not been seen by the model yet.
func (a *Agent) lastReply() int {
	for i := len(a.messages) - 1; i >= 0; i-- {
		if a.messages[i].Role == "assistant" {
			return i
		}
	}
	return 0
}

// compactContext purges large file slices from history once a turn finishes,
// then trims the history to its message budget.
func (a *Agent) compactContext() {
	a.redactSlices(len(a.messages))
	a.trimHistory()
}

// redactSlices replaces large file slices before index end with a line naming
// what was there, so the model knows what to ask for again.
func (a *Agent) redactSlices(end int) {
	for i := range a.messages[:end] {
		m := &a.messages[i]
		if m.Role != "tool" || len(m.Content) <= a.opts.CompactThreshold || !strings.Contains(m.Content, " | ") {
			continue
		}
		name, _, _ := strings.Cut(m.Content, "\n")
		if strings.Contains(name, " | ") {
			name = "File slice"
		}
		m.Content = fmt.Sprintf("[%s redacted to save context]", name)
	}
}

// trimHistory drops the oldest exchanges once history exceeds its budget.
// Redaction bounds how large any single message gets but not how many there
// are, so without this a long session still grows without limit.
//
// The opening messages are always kept, and trimming never leaves a leading tool
// result: a tool message that outlived the assistant call it answers is a
// dangling reference the model cannot interpret.
func (a *Agent) trimHistory() {
	budget := a.opts.MaxHistoryMessages
	if budget <= 0 || len(a.messages)-a.bodyStart() <= budget {
		return
	}
	cut := len(a.messages) - budget
	for cut < len(a.messages) && a.messages[cut].Role == "tool" {
		cut++
	}
	a.dropBefore(cut)
}

// bodyStart is the index of the first conversational message, after the opening
// messages and the note about dropped ones.
func (a *Agent) bodyStart() int {
	if a.dropped > 0 {
		return a.seedLen() + 1
	}
	return a.seedLen()
}

// dropBefore removes the conversation before index cut and leaves one line
// saying how much is gone. Without it the model would take what remains for the
// whole conversation.
func (a *Agent) dropBefore(cut int) {
	start := a.bodyStart()
	if cut <= start {
		return
	}
	a.dropped += cut - start
	keep := a.seedLen()
	rest := a.messages[cut:]
	a.messages = append(a.messages[:keep:keep], llm.Message{
		Role:    "system",
		Content: fmt.Sprintf("[%d earlier messages were dropped to save context]", a.dropped),
	})
	a.messages = append(a.messages, rest...)
	a.requestStart = max(a.requestStart-cut, 0) + keep + 1
}

// TokenBudget reports the per-turn prompt-token limit, zero for none, and the
// estimated cost of the next model call.
func (a *Agent) TokenBudget() (limit, next int) {
	return a.opts.MaxPromptTokens, a.estimateTokens()
}

// SetTokenBudget changes the per-turn prompt-token limit. Zero removes it.
func (a *Agent) SetTokenBudget(limit int) { a.opts.MaxPromptTokens = limit }
