package agent

import (
	"slices"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// planPrompt is added to the system prompt in plan mode.
const planPrompt = "Plan mode is on. When asked for a change, reply with a plan for it: which files, and the exact new text. " +
	"Do not refuse; the user will read the plan, turn plan mode off and ask you to carry it out. Until then only the reading tools are available."

// planOverNote goes with the next request once plan mode is turned off, since the
// conversation so far was held under the old rules.
const planOverNote = "[Plan mode is now off. You can change files and run commands again, using your tools.]\n\n"

// changingTools can alter the project, so plan mode withdraws them. A command
// counts: metron cannot tell what one will do.
var changingTools = []string{tools.ToolApplyPatch, tools.ToolEditFile, tools.ToolRunCommand}

// SetPlanMode turns read-only mode on or off and keeps the conversation.
func (a *Agent) SetPlanMode(on bool) {
	a.planOver = ""
	if a.opts.PlanMode && !on {
		a.planOver = planOverNote
	}
	a.opts.PlanMode = on
	a.equip()
	a.reseed()
}

// PlanMode reports whether read-only mode is on.
func (a *Agent) PlanMode() bool { return a.opts.PlanMode }

// equip decides which tools the model is offered.
func (a *Agent) equip() {
	off := a.opts.DisabledTools
	if a.opts.PlanMode {
		off = slices.Concat(off, changingTools)
	}
	a.advertised = advertise(a.unavailable, off)
	a.schemas = make([]llm.Tool, 0, len(a.advertised))
	for _, name := range a.advertised {
		a.schemas = append(a.schemas, describeTool(name, a.opts.Env))
	}
}

// reseed rebuilds the opening messages and keeps the conversation after them.
func (a *Agent) reseed() {
	body := a.messages[a.seedLen():]
	a.messages = a.seed()
	a.seedCount = len(a.messages)
	a.messages = append(a.messages, body...)
}
