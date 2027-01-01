package agent

import (
	"fmt"
	"strings"
)

// Undo reverses the edits of the most recent task that made any, and returns a
// line for the operator. The model is told with the next request, since what it
// remembers of those files is no longer true.
func (a *Agent) Undo() (string, error) {
	files, err := a.opts.Env.UndoLast()
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "Nothing to undo.", nil
	}
	names := strings.Join(files, ", ")
	a.undone += fmt.Sprintf("(I undid your edits to %s. Read those files again before relying on them.)\n\n", names)
	return "Restored " + names + ".", nil
}
