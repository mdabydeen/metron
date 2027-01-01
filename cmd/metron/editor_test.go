package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/tools"
)

// editorProject is a project with a.go and a credentials file.
func editorProject(t *testing.T) tools.Env {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.go", ".env"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return tools.Env{Root: root}
}

func TestEditorRequestBecomesAPrompt(t *testing.T) {
	env := editorProject(t)
	abs, _ := json.Marshal(filepath.Join(env.Root, "a.go"))
	req, err := readEditorRequest(strings.NewReader(`{"task":"Fix it","selection":{"path":` + string(abs) +
		`,"start_line":4,"text":"x := 1"},"diagnostics":[{"path":"a.go","line":4,"column":1,"message":"x unused"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := req.prompt(env)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Fix it\n", "from a.go line 4", "x := 1", "at a.go:4: x unused"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt = %q, want %q", got, want)
		}
	}
}

func TestEditorRequestsThatAreRefused(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"no task":       {`{"task":" "}`, "needs a task"},
		"unknown field": {`{"task":"x","files":[]}`, "unknown field"},
		"too large":     {strings.Repeat(" ", maxEditorInput+1), "over 65536 bytes"},
	} {
		if _, err := readEditorRequest(strings.NewReader(tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}
	if _, err := readEditorRequest(iotest.ErrReader(errors.New("broken pipe"))); err == nil {
		t.Error("a failed read was accepted")
	}

	env := editorProject(t)
	for _, body := range []string{
		`{"task":"x","selection":{"path":".env","text":"SECRET=1"}}`,
		`{"task":"x","diagnostics":[{"path":"../other.go","line":1}]}`,
	} {
		req, err := readEditorRequest(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := req.prompt(env); err == nil {
			t.Errorf("prompt = %q, want the path refused", got)
		}
	}
}

func TestDiagnosticsComeFromTheFinalChecks(t *testing.T) {
	env := editorProject(t)
	command := agent.ToolRun{Name: tools.ToolRunCommand, Output: "$ go vet\nexit status 1\nvet: ./a.go:3:5: undefined: y\nmissing.go:1:1: no such file\n../b.go:1: outside\n"}
	stale := agent.ToolRun{Name: tools.ToolRunCommand, Output: "a.go:9:9: fixed since\n"}

	got := diagnosticsIn(env, agent.Report{Tools: []agent.ToolRun{stale, command}})
	if want := []diagnostic{{"a.go", 3, 5, "undefined: y"}}; !slices.Equal(got, want) {
		t.Errorf("from the last command: %+v, want %+v", got, want)
	}

	got = diagnosticsIn(env, agent.Report{Tools: []agent.ToolRun{stale}, Checks: []agent.Check{{Output: "a.go:7: no column"}, {}}})
	if want := []diagnostic{{"a.go", 7, 0, "no column"}}; !slices.Equal(got, want) {
		t.Errorf("from the checks: %+v, want %+v", got, want)
	}
}

func TestInputJSONRunsARequest(t *testing.T) {
	patchingServer(t)
	var out, errOut strings.Builder
	code := runMain([]string{"--input-json", "--json", "--yes"}, strings.NewReader(`{"task":"change it","selection":{"path":"target.txt","start_line":1,"text":"alpha"}}`), &out, &errOut)
	var got result
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil || code != 0 || got.Diagnostics == nil || len(got.FilesChanged) != 1 {
		t.Fatalf("code %d, %v, stdout %s, stderr %s", code, err, out.String(), errOut.String())
	}
}

func TestInputJSONFailures(t *testing.T) {
	patchingServer(t)
	for name, tc := range map[string]struct {
		args []string
		in   string
		code int
		want string
	}{
		"with -p":        {[]string{"--input-json", "-p", "x"}, "", 2, "not both"},
		"bad request":    {[]string{"--input-json"}, "{", 2, "--input-json:"},
		"forbidden path": {[]string{"--input-json"}, `{"task":"x","selection":{"path":"../x"}}`, 2, "--input-json:"},
	} {
		var out, errOut strings.Builder
		if code := runMain(tc.args, strings.NewReader(tc.in), &out, &errOut); code != tc.code || !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%s: code %d, stderr %q", name, code, errOut.String())
		}
	}
}
