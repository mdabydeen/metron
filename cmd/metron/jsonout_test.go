package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/agent"
)

func (*fakeConversation) Report() agent.Report { return agent.Report{} }

// patchingServer replies with a patch to target.txt and then an answer.
func patchingServer(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	writeGitRepoForTest(t)
	diff := "--- a/target.txt\n+++ b/target.txt\n@@ -1 +1 @@\n-alpha\n+omega\n"
	oneShotServer(t, []string{
		`{"message":{"role":"assistant","tool_calls":[{"function":{"name":"apply_patch","arguments":` +
			mustJSONMain(t, map[string]any{"diff": diff}) + `}}]},"done":true}`,
		`{"message":{"role":"assistant","content":"Changed it."},"done":true,"prompt_eval_count":7,"eval_count":3}`,
	})
}

func runJSON(t *testing.T, args ...string) (code int, out, errOut bytes.Buffer) {
	t.Helper()
	code = runMain(args, strings.NewReader(""), &out, &errOut)
	return code, out, errOut
}

func TestJSONOutputIsOneObject(t *testing.T) {
	patchingServer(t)
	code, out, _ := runJSON(t, "-p", "change it", "--yes", "--json")

	var got result
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, out.String())
	}
	if code != 0 || !got.OK || got.Answer != "Changed it." || got.PromptTokens != 7 || got.GeneratedTokens != 3 {
		t.Errorf("code %d, result %+v", code, got)
	}
	if !slices.Equal(got.FilesChanged, []string{"target.txt"}) || len(got.Tools) != 1 || got.Tools[0].Name != "apply_patch" {
		t.Errorf("files %v, tools %+v", got.FilesChanged, got.Tools)
	}
	if got.Checks == nil {
		t.Error("checks is null, want an empty list")
	}
}

func TestEventsEndWithTheResult(t *testing.T) {
	patchingServer(t)
	_, out, _ := runJSON(t, "-p", "change it", "--yes", "--events")

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"type":"tool"`) || !strings.Contains(lines[1], `"type":"result"`) {
		t.Fatalf("stdout = %s, want a tool line and a result line", out.String())
	}
}

func TestAFailedRequestStillPrintsJSON(t *testing.T) {
	gitDir(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	t.Setenv("OLLAMA_HOST", srv.URL)
	t.Setenv("PATH", t.TempDir()) // no ripgrep, which is worth a warning
	code, out, errOut := runJSON(t, "-p", "anything", "--json")
	if !strings.Contains(errOut.String(), "warning:") {
		t.Errorf("stderr = %q, want the missing tools reported", errOut.String())
	}

	var got result
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out.String())
	}
	if code != 1 || got.OK || got.Error == "" || got.FilesChanged == nil {
		t.Errorf("code %d, result %+v", code, got)
	}
}

func TestJSONOutputNeedsAPrompt(t *testing.T) {
	for _, flag := range []string{"--json", "--events"} {
		if code, _, errOut := runJSON(t, flag); code != 2 || !strings.Contains(errOut.String(), "need -p") {
			t.Errorf("%s alone: code %d, stderr %q", flag, code, errOut.String())
		}
	}
}

func TestOneShotWithYesKeepsProgressOffStdout(t *testing.T) {
	patchingServer(t)
	_, out, errOut := runJSON(t, "-p", "change it", "--yes")
	if out.String() != "Changed it.\n" || !strings.Contains(errOut.String(), "[executing: apply_patch]") {
		t.Fatalf("stdout = %q, stderr = %q", out.String(), errOut.String())
	}
}
