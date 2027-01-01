package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

type chatFunc func() (*llm.Reply, error)

func (f chatFunc) Chat(context.Context, []llm.Message, []llm.Tool) (*llm.Reply, error) { return f() }

func called(name, value string) chatFunc {
	var call llm.ToolCall
	call.Function.Name = name
	call.Function.Arguments = map[string]any{"value": value}
	return func() (*llm.Reply, error) {
		return &llm.Reply{Message: llm.Message{ToolCalls: []llm.ToolCall{call}}}, nil
	}
}

func TestProbeToolCall(t *testing.T) {
	for name, tc := range map[string]struct {
		chat chatFunc
		code int
		want string
	}{
		"works":          {called("metron_probe", "ready"), 0, "tool call: ok"},
		"wrong tool":     {called("other", "ready"), 1, `called "other"`},
		"wrong argument": {called("metron_probe", "x"), 1, "value:x"},
		"text":           {func() (*llm.Reply, error) { return &llm.Reply{}, nil }, 1, "answered in text"},
		"error":          {func() (*llm.Reply, error) { return nil, errors.New("no server") }, 1, "no server"},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if code := probeToolCall(t.Context(), &out, tc.chat); code != tc.code || !strings.Contains(out.String(), tc.want) {
				t.Errorf("code %d, output %q", code, out.String())
			}
		})
	}
}

func TestDoctorProbesToolsOnRequest(t *testing.T) {
	t.Chdir(t.TempDir())
	bin := t.TempDir()
	for name, body := range map[string]string{
		"rg":    "exit 0",
		"ctags": "echo 'Universal Ctags 6.1.0'",
		"git":   "case \"$2\" in --is-inside-work-tree) echo true;; --show-toplevel) pwd;; esac",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	oneShotServer(t, []string{
		`{"capabilities":["tools"]}`,
		`{"message":{"role":"assistant","content":"{\"name\": \"metron_probe\"}"},"done":true}`,
	})

	code, out, _ := runJSON(t, "--doctor", "--probe-tools")
	if code != 1 || !strings.Contains(out.String(), "doctor: ready\ntool call: fail") {
		t.Fatalf("code %d, stdout %q, want the probe to fail after a clean doctor", code, out.String())
	}
}

func TestProbeToolsNeedsDoctor(t *testing.T) {
	if code, _, errOut := runJSON(t, "--probe-tools"); code != 2 || !strings.Contains(errOut.String(), "needs --doctor") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}
