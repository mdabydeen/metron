package agent

import (
	"encoding/json"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// repeats counts tool calls that came back with the same result as before. Once
// that keeps happening the model is stuck, and every further turn costs tokens
// for nothing.
type repeats map[string]int

// add records a call and its result, and returns how often that exact pair has
// been seen. A new result from a tool that can change files starts the count
// again, since reading or testing once more is then worth doing.
func (r repeats) add(call llm.ToolCall, output string) int {
	args, _ := json.Marshal(call.Function.Arguments) // decoded from JSON, so it encodes
	key := call.Function.Name + "\x00" + string(args) + "\x00" + output
	switch call.Function.Name {
	case tools.ToolApplyPatch, tools.ToolEditFile, tools.ToolRunCommand:
		if r[key] == 0 {
			clear(r)
		}
	}
	r[key]++
	return r[key]
}
