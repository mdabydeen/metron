package main

import (
	"io"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/internal/config"
)

func (f *fakeConversation) SetModel(agent.Chatter, int, int) { f.messages = nil }

func profiles() config.Config {
	cfg := config.Defaults()
	cfg.ModelProfiles = map[string]config.ModelProfile{
		"small":  {Model: "tiny"},
		"remote": {Model: "big", Endpoint: "http://example.com/api/chat"},
	}
	return cfg
}

func TestModelCommandSwitchesInANewConversation(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), false)
	before := r.id
	var out strings.Builder
	cfg, ok := modelCommand(&out, "/model small", profiles(), r, true)
	if !ok || cfg.Model != "tiny" || r.model != "tiny" {
		t.Fatalf("handled %v, model %q, session model %q", ok, cfg.Model, r.model)
	}
	if bot.messages != nil || r.id == before {
		t.Error("the old conversation or session carried over")
	}
	if strings.Contains(out.String(), "warning") {
		t.Errorf("output = %q, want no warning for a local model", out.String())
	}
}

func TestModelCommandWarnsAboutARemoteServer(t *testing.T) {
	r, _, _ := testRecorder(t, t.TempDir(), false)
	var out strings.Builder
	modelCommand(&out, "/model remote", profiles(), r, false)
	if !strings.Contains(out.String(), "warning") {
		t.Errorf("output = %q, want the remote endpoint named", out.String())
	}
}

func TestModelCommandListsAndRefuses(t *testing.T) {
	r, bot, _ := testRecorder(t, t.TempDir(), false)
	for input, want := range map[string]string{"/model": "/model small  (tiny)", "/model nope": "no model profile"} {
		var out strings.Builder
		cfg, ok := modelCommand(&out, input, profiles(), r, false)
		if !ok || cfg.Model != config.Defaults().Model || bot.messages == nil || !strings.Contains(out.String(), want) {
			t.Errorf("%s: handled %v, model %q, output %q", input, ok, cfg.Model, out.String())
		}
	}
	if _, ok := modelCommand(io.Discard, "/models", profiles(), r, false); ok {
		t.Error("/models was taken for /model")
	}
}

func TestTheREPLKeepsTheSwitchedModel(t *testing.T) {
	r, _, _ := testRecorder(t, t.TempDir(), false)
	var out strings.Builder
	run(t.Context(), replFor("/model small\n/model\nexit\n"), &out, profiles(), "", testEnv(t), r, false)
	if !strings.Contains(out.String(), "Current model: tiny") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestModelProfileFlag(t *testing.T) {
	gitDir(t)
	if code, _, errOut := runJSON(t, "--model-profile", "nope", "-p", "x"); code != 2 || !strings.Contains(errOut.String(), "no model profile") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}
