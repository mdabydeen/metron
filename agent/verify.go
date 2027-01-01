package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// verify runs the operator's checks if the current task changed any file, and
// returns the ones that failed. A check the operator declines is skipped.
func (a *Agent) verify(ctx context.Context) ([]Check, error) {
	if !a.opts.Env.Undo.Changed() {
		return nil, nil
	}
	var failed []Check
	a.report.Checks = []Check{}
	record := func(command, status, output string) {
		a.report.Checks = append(a.report.Checks, Check{command, status, output})
		fmt.Fprintf(a.progress(), "\033[33m[check %s: %s]\033[0m\n", status, command)
	}
	for _, command := range a.opts.VerificationCommands {
		if a.opts.Approve != nil && !a.opts.Approve("command", command) {
			record(command, "skipped", "")
			continue
		}
		output := a.opts.Env.RunCommand(ctx, command)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tools.CommandPassed(command, output) {
			record(command, "passed", output)
			continue
		}
		record(command, "failed", output)
		failed = append(failed, Check{command, "failed", output})
	}
	return failed, nil
}

// repairRequest asks the model to fix what the checks found.
func (a *Agent) repairRequest(failed []Check) llm.Message {
	outputs := make([]string, len(failed))
	for i, check := range failed {
		outputs[i] = check.Output
	}
	content := "These checks fail after your edits. Fix the cause, then finish.\n" + strings.Join(outputs, "\n")
	return llm.Message{Role: "user", Content: tools.BoundOutput(content, a.opts.Env.Budgets.MaxToolOutputBytes)}
}

// checksFailed is the error for checks that still fail when no repair is left.
func checksFailed(failed []Check, repairs int) error {
	commands := make([]string, len(failed))
	for i, check := range failed {
		commands[i] = check.Command
	}
	return fmt.Errorf("checks failed after %d repair attempt(s): %s. The edits are still in place",
		repairs, strings.Join(commands, ", "))
}
