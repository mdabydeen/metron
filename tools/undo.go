package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Limits on what undo keeps in memory. The oldest task goes first.
const (
	maxUndoTasks = 10
	maxUndoBytes = 32 << 20
)

// fileChange is one file before and after a task. lost says why the file cannot
// be restored, when it cannot.
type fileChange struct {
	before, after fileState
	lost          string
}

// UndoLog remembers what the edit tools changed, one entry per task. It lives in
// memory only. Changes made by run_command are not recorded.
type UndoLog struct {
	tasks []map[string]fileChange
}

// Begin starts a new task. Edits from here on are undone together.
func (l *UndoLog) Begin() {
	l.dropEmpty()
	l.tasks = append(l.tasks, map[string]fileChange{})
	l.tasks = l.tasks[max(0, len(l.tasks)-maxUndoTasks):]
}

// dropEmpty removes the newest tasks that changed nothing.
func (l *UndoLog) dropEmpty() {
	for len(l.tasks) > 0 && len(l.tasks[len(l.tasks)-1]) == 0 {
		l.tasks = l.tasks[:len(l.tasks)-1]
	}
}

// Changed reports whether the current task has changed any file.
func (l *UndoLog) Changed() bool {
	return len(l.tasks) > 0 && len(l.tasks[len(l.tasks)-1]) > 0
}

func (l *UndoLog) bytes() int {
	total := 0
	for _, task := range l.tasks {
		for _, change := range task {
			total += len(change.before.data) + len(change.after.data)
		}
	}
	return total
}

// recordEdit notes the named files as they are now. The function it returns is
// called once the edit is written, and records what became of them. An edit is
// never refused because it cannot be undone; undo says so instead.
func (e Env) recordEdit(paths []string) func() {
	if e.Undo == nil {
		return func() {}
	}
	if len(e.Undo.tasks) == 0 {
		e.Undo.Begin()
	}
	task := e.Undo.tasks[len(e.Undo.tasks)-1]
	pending := map[string]fileChange{}
	for _, path := range paths {
		// A path that does not resolve was refused before getting here.
		resolved, _ := e.resolve(path)
		before, err := readState(resolved)
		change := fileChange{before: before}
		if err != nil {
			change.lost = err.Error()
		}
		if prior, ok := task[resolved]; ok {
			change.before, change.lost = prior.before, prior.lost
			if !sameState(before, prior.after) {
				change.lost = "it was also changed outside metron during the task"
			}
		}
		pending[resolved] = change
	}
	return func() {
		for path, change := range pending {
			// If this fails, the empty state will not match at undo time, and
			// undo reports a conflict.
			change.after, _ = readState(path)
			if change.lost != "" || !sameState(change.before, change.after) {
				task[path] = change
			} else {
				delete(task, path)
			}
		}
		for e.Undo.bytes() > maxUndoBytes && len(e.Undo.tasks) > 1 {
			e.Undo.tasks = e.Undo.tasks[1:]
		}
	}
}

// ChangedFiles names the files the current task has changed with the edit tools.
func (e Env) ChangedFiles() []string {
	if e.Undo == nil || !e.Undo.Changed() {
		return []string{}
	}
	_, names := e.taskFiles(e.Undo.tasks[len(e.Undo.tasks)-1])
	return names
}

// taskFiles lists a task's files in order, as full paths and as the names an
// operator knows them by.
func (e Env) taskFiles(task map[string]fileChange) (paths, names []string) {
	for path := range task {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		names = append(names, filepath.ToSlash(strings.TrimPrefix(path, e.Root+string(filepath.Separator))))
	}
	return paths, names
}

// UndoLast restores the files the most recent task changed, and returns their
// names. It restores all of them or none: a file that changed since is a
// conflict, so an operator's own edits are never overwritten.
func (e Env) UndoLast() ([]string, error) {
	if e.Undo == nil {
		return nil, nil
	}
	e.Undo.dropEmpty()
	if len(e.Undo.tasks) == 0 {
		return nil, nil
	}
	task := e.Undo.tasks[len(e.Undo.tasks)-1]
	paths, names := e.taskFiles(task)
	for i, path := range paths {
		if lost := task[path].lost; lost != "" {
			return nil, fmt.Errorf("nothing was undone: %s cannot be restored: %s", names[i], lost)
		}
		resolved, err := e.resolve(path)
		if err != nil || resolved != path {
			return nil, fmt.Errorf("nothing was undone: the path %s now leads somewhere else", names[i])
		}
		now, err := readState(path)
		if err != nil || !sameState(now, task[path].after) {
			return nil, fmt.Errorf("nothing was undone: %s has changed since the edit", names[i])
		}
	}

	for i, path := range paths {
		if err := restoreState(path, task[path].before); err != nil {
			for _, done := range paths[:i] {
				err = errors.Join(err, restoreState(done, task[done].after))
			}
			return nil, fmt.Errorf("undo failed: %w", err)
		}
	}
	e.Undo.tasks = e.Undo.tasks[:len(e.Undo.tasks)-1]
	_ = os.Remove(e.tagsFile())
	return names, nil
}

// restoreState puts a file back to a recorded state, which may be absence.
func restoreState(path string, state fileState) error {
	if !state.exists {
		return os.Remove(path)
	}
	// git removes a directory when a patch deletes the last file in it.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeState(path, state)
}
