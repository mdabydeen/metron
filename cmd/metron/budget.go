package main

import (
	"fmt"
	"io"
	"strconv"
)

// budgetCommand shows the per-turn token limit, or changes it for this session.
func budgetCommand(out io.Writer, arg string, bot stepper) {
	if arg == "off" {
		arg = "0"
	}
	if arg != "" {
		limit, err := strconv.Atoi(arg)
		if err != nil || limit < 0 {
			fmt.Fprintf(out, "%q is not a token count. Try /budget 8000 or /budget off.\n", arg)
			return
		}
		bot.SetTokenBudget(limit)
	}
	limit, next := bot.TokenBudget()
	if limit == 0 {
		fmt.Fprintf(out, "No per-turn token limit. The next model call is about %d tokens.\n", next)
		return
	}
	fmt.Fprintf(out, "Limit: %d prompt tokens per turn. The next model call is about %d.\n", limit, next)
}
