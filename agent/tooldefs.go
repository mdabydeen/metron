package agent

import (
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

// toolDefs holds the schema of every tool metron implements, keyed by name.
var toolDefs = map[string]llm.Tool{
	tools.ToolListFiles: {
		Type: "function",
		Function: map[string]any{
			"name":        "list_files",
			"description": "List files in the project, optionally narrowed by a glob such as 'internal/**/*.go'.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern": map[string]any{"type": "string"},
				},
			},
		},
	},
	tools.ToolFindSymbol: {
		Type: "function",
		Function: map[string]any{
			"name":        "find_symbol",
			"description": "Lookup definition locations for structs, functions, or types.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"symbol": map[string]any{"type": "string"},
				},
				"required": []string{"symbol"},
			},
		},
	},
	tools.ToolSearchText: {
		Type: "function",
		Function: map[string]any{
			"name":        "search_text",
			"description": "Run a scoped ripgrep across files.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern": map[string]any{"type": "string"},
					"path":    map[string]any{"type": "string"},
					"glob":    map[string]any{"type": "string"},
					"literal": map[string]any{"type": "boolean"},
				},
				"required": []string{"pattern"},
			},
		},
	},
	tools.ToolViewSlice: {
		Type: "function",
		Function: map[string]any{
			"name":        "view_slice",
			"description": "Extract specific line ranges from a file. Keep ranges narrow.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":  map[string]any{"type": "string"},
					"start": map[string]any{"type": "integer"},
					"end":   map[string]any{"type": "integer"},
				},
				"required": []string{"path", "start", "end"},
			},
		},
	},
	tools.ToolEditFile: {
		Type: "function",
		Function: map[string]any{
			"name": "edit_file",
			// Every word here is paid for on every request, so the description
			// carries only what the model gets wrong without it: quote verbatim,
			// match exactly once, and the two empty-string special cases.
			"description": "Replace lines in a file. 'search' quotes the lines to replace verbatim; " +
				"it is matched, not numbered, so it must occur exactly once -- quote more " +
				"surrounding lines if it would not. Empty 'replace' deletes them. " +
				"Empty 'search' creates the file from 'replace'.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":    map[string]any{"type": "string"},
					"search":  map[string]any{"type": "string"},
					"replace": map[string]any{"type": "string"},
				},
				"required": []string{"path", "search", "replace"},
			},
		},
	},
	tools.ToolRunCommand: {
		Type: "function",
		Function: map[string]any{
			"name": "run_command",
			"description": "Run one permitted command in the project and return its exit status and output. " +
				"There is no shell: the command is split on whitespace and executed directly, so pipes, " +
				"redirection, globs, quotes and ; && || are not interpreted.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string"},
				},
				"required": []string{"command"},
			},
		},
	},
	tools.ToolApplyPatch: {
		Type: "function",
		Function: map[string]any{
			"name":        "apply_patch",
			"description": "Apply standard unified diff via git apply.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"diff": map[string]any{"type": "string"},
				},
				"required": []string{"diff"},
			},
		},
	},
}
