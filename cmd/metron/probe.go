package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/llm"
)

var probeTool = llm.Tool{Type: "function", Function: map[string]any{
	"name":        "metron_probe",
	"description": "Report that tool calls work.",
	"parameters": map[string]any{
		"type":       "object",
		"properties": map[string]any{"value": map[string]any{"type": "string"}},
		"required":   []string{"value"},
	},
}}

// probeToolCall asks the model for one tool call and checks what comes back.
// Nothing is executed and no project content is sent. It returns an exit code.
func probeToolCall(ctx context.Context, out io.Writer, client agent.Chatter) int {
	reply, err := client.Chat(ctx, []llm.Message{{
		Role: "user", Content: "Call the metron_probe tool once, with value set to ready.",
	}}, []llm.Tool{probeTool})
	switch {
	case err != nil:
		fmt.Fprintf(out, "tool call: fail (%v)\n", err)
	case len(reply.ToolCalls) == 0:
		fmt.Fprintln(out, "tool call: fail (the model answered in text instead; try another model)")
	case reply.ToolCalls[0].Function.Name != "metron_probe" || reply.ToolCalls[0].Function.Arguments["value"] != "ready":
		fmt.Fprintf(out, "tool call: fail (the model called %q with %v)\n",
			reply.ToolCalls[0].Function.Name, reply.ToolCalls[0].Function.Arguments)
	default:
		fmt.Fprintln(out, "tool call: ok")
		return 0
	}
	return 1
}
