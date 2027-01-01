package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// hookTimeout bounds one run of the hook, which happens before every tool call.
const hookTimeout = 10 * time.Second

// maxHookReason bounds what the hook can add to the conversation.
const maxHookReason = 1000

// Blocked asks the operator's hook about a tool call. It returns a message for
// the model if the call may not run, and "" if it may. The hook gets the call as
// JSON on stdin and allows it by exiting with status 0. Any failure, including a
// hook that is missing or too slow, blocks the call.
func (e Env) Blocked(ctx context.Context, tool string, args map[string]any) string {
	if len(e.Hook) == 0 {
		return ""
	}
	call, err := json.Marshal(map[string]any{"tool": tool, "args": args})
	if err != nil {
		return blockedBy(tool, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, e.Hook[0], e.Hook[1:]...)
	cmd.Dir = e.Root
	cmd.Stdin = bytes.NewReader(call)
	setProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	cmd.WaitDelay = commandWaitDelay

	out, err := capture(cmd)
	if err == nil {
		return ""
	}
	reason := strings.TrimSpace(clipOutput(string(out), maxHookReason))
	if reason == "" {
		reason = err.Error()
	}
	return blockedBy(tool, reason)
}

func blockedBy(tool, reason string) string {
	return fmt.Sprintf("This %s call was blocked by the operator's pre_tool_hook: %s\nDo not repeat it.", tool, reason)
}
