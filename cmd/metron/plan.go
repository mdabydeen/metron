package main

import (
	"fmt"
	"io"
)

// planCommand handles /plan, which turns read-only mode on or off.
func (r *recorder) planCommand(out io.Writer, input string) bool {
	if input != "/plan" {
		return false
	}
	r.SetPlanMode(!r.PlanMode())
	if r.PlanMode() {
		fmt.Fprintln(out, "Plan mode is on: the model can read but not edit or run commands. /plan turns it off.")
	} else {
		fmt.Fprintln(out, "Plan mode is off.")
	}
	return true
}
