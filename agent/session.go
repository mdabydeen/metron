package agent

import (
	"slices"

	"github.com/mdabydeen/metron/llm"
)

// Messages returns a copy of the conversation, for saving.
func (a *Agent) Messages() []llm.Message { return slices.Clone(a.messages) }

// Restore replaces the conversation with a saved one. Only what the user and the
// model said comes back: the opening messages are rebuilt for this machine, and
// tool calls and results are left out because the code may have changed. Any
// other role is dropped, since a saved file must not be able to give
// instructions with system authority.
func (a *Agent) Restore(messages []llm.Message) {
	a.Reset()
	for _, m := range messages {
		if (m.Role == "user" || m.Role == "assistant") && len(m.ToolCalls) == 0 {
			a.messages = append(a.messages, m)
		}
	}
	a.trimHistory()
}
