package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// operatorHook reads pre_tool_hook from the operator's own file. Only one config
// file is used, so without this a repository could switch the hook off just by
// having a .metron.json. A file that cannot be read is an error, not no hook.
func operatorHook() ([]string, error) {
	path, err := UserFile()
	if err != nil {
		return nil, nil // no home directory, so no file either
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read pre_tool_hook: %w", err)
	}
	var own struct {
		PreToolHook []string `json:"pre_tool_hook"`
	}
	if err := json.Unmarshal(data, &own); err != nil {
		return nil, fmt.Errorf("read pre_tool_hook from %s: %w", path, err)
	}
	return own.PreToolHook, nil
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
