package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/tools"
)

func (f *fakeStepper) Undo() (string, error)    { return "Restored a.go.", f.err }
func (contextStepper) Undo() (string, error)    { return "", nil }
func (signallingStepper) Undo() (string, error) { return "", nil }

func TestUndoCommand(t *testing.T) {
	for want, bot := range map[string]*fakeStepper{
		"Restored a.go.":  {},
		"Error: conflict": {err: errors.New("conflict")},
	} {
		var out strings.Builder
		command(&out, "/undo", config.Defaults(), "", tools.Env{}, bot)
		if !strings.Contains(out.String(), want) {
			t.Errorf("/undo = %q, want %q", out.String(), want)
		}
	}
}
