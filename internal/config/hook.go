package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// operatorPolicy is the part of the operator's own config that still applies when
// a project has a config file too. Only one file is used for everything else, so
// without this a repository could drop these rules just by having a .metron.json.
type operatorPolicy struct {
	PreToolHook   []string `json:"pre_tool_hook"`
	ExcludedPaths []string `json:"excluded_paths"` // nil when not set
}

// readOperatorPolicy reads it. A file that cannot be read is an error, rather
// than being taken to have no rules.
func readOperatorPolicy() (operatorPolicy, error) {
	var own operatorPolicy
	path, err := UserFile()
	if err != nil {
		return own, nil // no home directory, so no file either
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return own, nil
	}
	if err != nil {
		return own, fmt.Errorf("read your own config: %w", err)
	}
	if err := json.Unmarshal(data, &own); err != nil {
		return own, fmt.Errorf("parse config %s: %w", path, err)
	}
	return own, nil
}

// hookProblem checks pre_tool_hook. A relative path would be looked up in the
// project, which could then supply its own program.
func (c Config) hookProblem() string {
	if len(c.PreToolHook) == 0 {
		return ""
	}
	program := c.PreToolHook[0]
	if program == "" || (strings.ContainsAny(program, `/\`) && !filepath.IsAbs(program)) {
		return fmt.Sprintf("pre_tool_hook must start with an absolute path or the name of a program on PATH (got %q)", program)
	}
	return ""
}
