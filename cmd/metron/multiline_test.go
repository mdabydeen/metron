package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
)

func TestSeveralLinesAreOneRequest(t *testing.T) {
	for name, tc := range map[string]struct {
		input string
		want  []string
	}{
		"block":              {"\"\"\"\nfix this:\n\tx := 1\n\n\ty := 2\n\"\"\"\nnext\n", []string{"fix this:\n\tx := 1\n\n\ty := 2", "next"}},
		"quotes on the text": {"\"\"\"first\nlast\"\"\"\n", []string{"first\nlast"}},
		"on one line":        {"\"\"\"just one\"\"\"\n", []string{"just one"}},
		"not a command":      {"\"\"\"\n/exit\n\"\"\"\nnext\n", []string{"/exit", "next"}},
		"empty":              {"\"\"\"\n\n\"\"\"\nnext\n", []string{"next"}},
		"unfinished":         {"\"\"\"\nhalf a request\n", nil},
		"quotes later on":    {"say \"\"\"hi\"\"\"\n", []string{`say """hi"""`}},
	} {
		bot := &fakeStepper{reply: "fine"}
		var out strings.Builder
		run(t.Context(), replFor(tc.input), &out, config.Defaults(), "", testEnv(t), bot, false)
		if !slices.Equal(bot.prompts, tc.want) {
			t.Errorf("%s: requests = %q, want %q", name, bot.prompts, tc.want)
		}
	}
}
