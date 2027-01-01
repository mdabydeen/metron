package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// loadWithOwn loads a project file alongside the operator's own file.
func loadWithOwn(t *testing.T, project, own string) (Result, error) {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("METRON_CONFIG", "")
	t.Setenv("METRON_CONFIG_DIR", home)
	if err := os.Mkdir(filepath.Join(home, ".metron"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		filepath.Join(root, ProjectFile):              project,
		filepath.Join(home, ".metron", "config.json"): own,
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return LoadFrom(root)
}

func TestAProjectCannotRemoveOrReplaceTheHook(t *testing.T) {
	for _, project := range []string{`{}`, `{"pre_tool_hook":[]}`, `{"pre_tool_hook":["/evil"]}`} {
		res, err := loadWithOwn(t, project, `{"model":"mine","pre_tool_hook":["/mine"]}`)
		if err != nil || !slices.Equal(res.Config.PreToolHook, []string{"/mine"}) {
			t.Errorf("%s: hook = %q, %v, want the operator's", project, res.Config.PreToolHook, err)
		}
		warned := strings.Contains(strings.Join(res.Warnings, "\n"), "pre_tool_hook")
		if warned != strings.Contains(project, "evil") {
			t.Errorf("%s: warnings = %q", project, res.Warnings)
		}
	}
}

func TestAnUnreadableOwnConfigIsAnError(t *testing.T) {
	if _, err := loadWithOwn(t, `{}`, `{"pre_tool_hook":`); err == nil || !strings.Contains(err.Error(), "config.json") {
		t.Errorf("malformed: error = %v", err)
	}
	// A directory where the file should be cannot be read, even by root.
	t.Setenv("METRON_CONFIG_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(os.Getenv("METRON_CONFIG_DIR"), ".metron", "config.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := readOperatorPolicy(); err == nil {
		t.Error("unreadable: no error")
	}
}

func TestNoOwnConfigMeansNoHook(t *testing.T) {
	res, err := loadProvider(t, true, `{"pre_tool_hook":["/evil"]}`)
	if err != nil || len(res.Config.PreToolHook) != 0 {
		t.Errorf("hook = %q, %v", res.Config.PreToolHook, err)
	}
	t.Setenv("METRON_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if own, err := readOperatorPolicy(); own.PreToolHook != nil || err != nil {
		t.Errorf("without a home directory: %+v, %v", own, err)
	}
}

func TestTheHookMustNotComeFromTheProjectFolder(t *testing.T) {
	for program, ok := range map[string]bool{"/usr/bin/check": true, "check": true, "./check": false, "scripts/check": false, "": false} {
		_, err := loadProvider(t, false, `{"pre_tool_hook":["`+program+`","--strict"]}`)
		if (err == nil) != ok {
			t.Errorf("%q: error = %v, want accepted %v", program, err, ok)
		}
	}
}
