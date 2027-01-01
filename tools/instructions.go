package tools

import "strings"

// ReadInstructions returns the project's instructions file, cut to limit bytes.
// A missing file is not an error, and a limit of zero turns the file off. The
// path obeys the same rules as any path a tool is given.
func (e Env) ReadInstructions(path string, limit int) (string, error) {
	if path == "" || limit <= 0 {
		return "", nil
	}
	resolved, err := e.resolve(path)
	if err != nil {
		return "", err
	}
	state, err := readState(resolved)
	if err != nil {
		return "", err
	}
	return BoundOutput(strings.TrimSpace(string(state.data)), limit), nil
}
