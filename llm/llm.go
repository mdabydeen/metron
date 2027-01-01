// Package llm holds the provider-neutral types shared by the agent loop and the
// clients that talk to a model, so the loop does not depend on any one API.
package llm

import (
	"io"
	"slices"
	"time"
)

type ToolCall struct {
	// ID pairs a call with its result for APIs that need it. Ollama sends none.
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"function"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// ToolName identifies which tool a role:"tool" message answers. Without it
	// a reply carrying several tool calls comes back as N anonymous results in
	// arrival order, leaving the model to guess the pairing -- exactly the
	// guessing the system prompt forbids.
	ToolName string `json:"tool_name,omitempty"`
	// ToolCallID is the ID of the call a role:"tool" message answers.
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type Tool struct {
	Type     string `json:"type"`
	Function any    `json:"function"`
}

// Usage is the token cost of one model call.
type Usage struct {
	PromptTokens int // tokens the request occupied, history included
	GenTokens    int // tokens the model produced
}

// Add accumulates the cost of another call.
func (u *Usage) Add(other Usage) {
	u.PromptTokens += other.PromptTokens
	u.GenTokens += other.GenTokens
}

// Reply pairs the model's message with what it cost to obtain.
type Reply struct {
	Message
	Usage Usage
	// Truncated reports that generation stopped at the output budget rather
	// than at the end of the reply.
	Truncated bool
}

// Options carries the per-request generation settings, the idle timeout and
// where streamed content is echoed.
type Options struct {
	Temperature     float64
	TopP            float64
	NumCtx          int
	MaxOutputTokens int

	// Timeout bounds silence, not total generation. A total deadline is the
	// wrong shape for a local model: a big one legitimately spends minutes on a
	// reply, and cutting it off mid-thought is the failure this avoids.
	Timeout time.Duration

	// Stream requests incremental output. When false the client waits for the
	// whole reply, which is what a scripted caller wants.
	Stream bool

	// Sink receives content as it arrives while streaming. nil discards it --
	// the assembled reply is returned either way.
	Sink io.Writer

	// Think is sent as the request's think field when non-nil: false or true
	// for models that switch reasoning on and off, or a level such as "low" for
	// models that grade it. nil leaves the choice to the model.
	Think any

	// APIKey is sent as a bearer token by clients whose API uses one.
	APIKey string
}

// DefaultOptions matches metron's built-in configuration.
func DefaultOptions() Options {
	return Options{Temperature: 0.1, TopP: 0.95, NumCtx: 16384, MaxOutputTokens: 4096, Timeout: 180 * time.Second}
}

// ModelInfo is the small part of a model's metadata that metron needs to
// decide whether a configured model can drive tools.
type ModelInfo struct {
	Capabilities []string `json:"capabilities"`
	// ToolSupportUnknown is set when the API does not report capabilities.
	ToolSupportUnknown bool `json:"-"`
}

// Supports reports whether the server advertised a named model capability.
func (m ModelInfo) Supports(capability string) bool {
	return slices.Contains(m.Capabilities, capability)
}
