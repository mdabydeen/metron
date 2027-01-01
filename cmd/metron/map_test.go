package main

import (
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/tools"
)

func (f *fakeStepper) RefreshMap() string    { return "map refreshed" }
func (contextStepper) RefreshMap() string    { return "" }
func (signallingStepper) RefreshMap() string { return "" }

func TestMapCommandReportsTheRefresh(t *testing.T) {
	var out strings.Builder
	bot := &fakeStepper{}
	if quit := command(&out, "/map", config.Defaults(), "", tools.Env{}, bot); quit {
		t.Fatal("command() = true, want the REPL to continue")
	}
	if !strings.Contains(out.String(), "map refreshed") || len(bot.prompts) != 0 {
		t.Fatalf("output = %q, prompts = %v", out.String(), bot.prompts)
	}
}
