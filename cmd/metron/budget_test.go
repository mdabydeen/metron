package main

import (
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/tools"
)

func (f *fakeStepper) TokenBudget() (int, int)    { return f.budget, 120 }
func (f *fakeStepper) SetTokenBudget(limit int)   { f.budget = limit }
func (contextStepper) TokenBudget() (int, int)    { return 0, 0 }
func (contextStepper) SetTokenBudget(int)         {}
func (signallingStepper) TokenBudget() (int, int) { return 0, 0 }
func (signallingStepper) SetTokenBudget(int)      {}

func TestBudgetCommand(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		limit       int
	}{
		{"/budget", "Limit: 500", 500},
		{"/budget 8000", "Limit: 8000", 8000},
		{"/budget off", "No per-turn token limit", 0},
		{"/budget lots", "not a token count", 500},
		{"/budget -5", "not a token count", 500},
		{"/budgets", "Unknown command", 500},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var out strings.Builder
			bot := &fakeStepper{budget: 500}
			command(&out, tc.input, config.Defaults(), "", tools.Env{}, bot)
			if !strings.Contains(out.String(), tc.want) || bot.budget != tc.limit {
				t.Fatalf("output = %q, limit = %d; want %q and %d", out.String(), bot.budget, tc.want, tc.limit)
			}
		})
	}
}
