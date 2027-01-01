package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// customDir holds the operator's own commands, one prompt per .md file. The
// model's tools may not touch .metron, so it cannot write a command itself.
const customDir = ".metron/commands"

// maxCustomCommand bounds a command file, since its text is sent to the model.
const maxCustomCommand = 8 << 10

var customName = regexp.MustCompile(`^/([A-Za-z0-9][A-Za-z0-9_-]*)(?:\s+(.*))?$`)

// builtin reports whether metron has a command of this name. It reads the help
// text, which lists them all.
func builtin(name string) bool {
	return slices.Contains(strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(helpText)), "/"+name)
}

// customCommand returns the prompt for input if it names one of the operator's
// own commands, and ok false if it does not.
func customCommand(root, input string) (prompt string, ok bool, err error) {
	m := customName.FindStringSubmatch(input)
	if m == nil || builtin(m[1]) {
		return "", false, nil
	}
	dir, err := os.OpenRoot(root) // refuses a link that leads outside the project
	if err != nil {
		return "", false, nil
	}
	defer func() { _ = dir.Close() }()

	file := path.Join(customDir, m[1]+".md")
	info, err := dir.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", true, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxCustomCommand {
		return "", true, fmt.Errorf("%s must be a regular file of at most %d bytes", file, maxCustomCommand)
	}
	data, err := dir.ReadFile(file)
	if err != nil {
		return "", true, err
	}
	prompt = strings.TrimSpace(string(data))
	if prompt == "" {
		return "", true, fmt.Errorf("%s is empty", file)
	}
	if strings.Contains(prompt, "$ARGUMENTS") {
		return strings.ReplaceAll(prompt, "$ARGUMENTS", m[2]), true, nil
	}
	return strings.TrimSpace(prompt + "\n\n" + m[2]), true, nil
}

// customHelp lists the operator's own commands for /help.
func customHelp(root string) string {
	files, _ := fs.Glob(os.DirFS(root), customDir+"/*.md")
	var names []string
	for _, file := range files {
		if name := strings.TrimSuffix(path.Base(file), ".md"); customName.MatchString("/"+name) && !builtin(name) {
			names = append(names, "/"+name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "\nYour own commands, from " + customDir + ": " + strings.Join(names, ", ")
}
