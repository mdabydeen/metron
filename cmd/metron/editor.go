package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/tools"
)

// maxEditorInput bounds the request an editor may send.
const maxEditorInput = 64 << 10

// editorRequest is what --input-json reads from stdin. Lines and columns count
// from one. Paths may be absolute or relative to the project.
type editorRequest struct {
	Task      string `json:"task"`
	Selection *struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		Text      string `json:"text"`
	} `json:"selection"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

// diagnostic is a message about one place in a file.
type diagnostic struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

func readEditorRequest(in io.Reader) (editorRequest, error) {
	var req editorRequest
	data, err := io.ReadAll(io.LimitReader(in, maxEditorInput+1))
	if err != nil {
		return req, err
	}
	if len(data) > maxEditorInput {
		return req, fmt.Errorf("the request is over %d bytes", maxEditorInput)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, err
	}
	if strings.TrimSpace(req.Task) == "" {
		return req, errors.New("the request needs a task")
	}
	return req, nil
}

// prompt turns the request into text for the model. A file the tools may not
// read is refused here too, so an editor cannot send its contents by selecting
// them.
func (r editorRequest) prompt(env tools.Env) (string, error) {
	var b strings.Builder
	b.WriteString(r.Task)
	if s := r.Selection; s != nil {
		path, err := env.RelativePath(s.Path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n\nSelected in the editor, from %s line %d. It may not be saved yet, so read the file before changing it:\n%s", path, s.StartLine, s.Text)
	}
	for _, d := range r.Diagnostics {
		path, err := env.RelativePath(d.Path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n\nReported by the editor at %s:%d: %s", path, d.Line, d.Message)
	}
	return b.String(), nil
}

var diagnosticLine = regexp.MustCompile(`^(?:vet: )?(.+?):(\d+):(?:(\d+):)? *(.+)$`)

// diagnosticsIn finds the file:line:column: messages in the final checks, or in
// the last command if no checks ran. Earlier output may describe problems that
// have since been fixed. Lines that do not name a project file are left out.
func diagnosticsIn(env tools.Env, report agent.Report) []diagnostic {
	var output string
	for _, run := range report.Tools {
		if run.Name == tools.ToolRunCommand {
			output = run.Output
		}
	}
	if len(report.Checks) > 0 {
		output = ""
		for _, check := range report.Checks {
			output += check.Output + "\n"
		}
	}
	found := []diagnostic{}
	for line := range strings.Lines(output) {
		m := diagnosticLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		path, err := env.RelativePath(m[1])
		if err != nil {
			continue
		}
		if info, err := os.Stat(filepath.Join(env.Root, path)); err != nil || info.IsDir() {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		column, _ := strconv.Atoi(m[3]) // zero when there is none
		found = append(found, diagnostic{path, n, column, m[4]})
	}
	return found
}
