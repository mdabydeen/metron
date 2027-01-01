package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupHome points the operator's config at an empty directory, and serves the
// model list of an Ollama that has two models.
func setupHome(t *testing.T) (file, endpoint string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("METRON_CONFIG", "")
	t.Setenv("METRON_CONFIG_DIR", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"name":"first"},{"name":"second"}]}`))
	}))
	t.Cleanup(srv.Close)
	return filepath.Join(home, ".metron", "config.json"), srv.URL + "/api/chat"
}

func writeConfig(t *testing.T, file, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func answerSetup(t *testing.T, answers ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := setup(t.Context(), strings.NewReader(strings.Join(answers, "\n")+"\n"), &out)
	return out.String(), err
}

func TestSetupSavesTheChosenModelAndKeepsOtherSettings(t *testing.T) {
	file, endpoint := setupHome(t)
	writeConfig(t, file, `{"max_turns":7,"model":"old"}`)
	out, err := answerSetup(t, "", endpoint, "2", "y")
	if err != nil {
		t.Fatalf("setup() = %v\n%s", err, out)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got["model"] != "second" || got["endpoint"] != endpoint || got["max_turns"] != 7.0 {
		t.Errorf("saved %s", b)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want it private", info.Mode())
	}
}

func TestSetupForAnotherProviderByFlag(t *testing.T) {
	file, _ := setupHome(t)
	t.Setenv("LM_KEY", "k")
	var out, errOut strings.Builder
	// A dead port: the list fails, and a typed name still works.
	in := strings.Join([]string{"openai", "http://127.0.0.1:1/v1/chat/completions", "LM_KEY", "typed", "yes"}, "\n")
	if code := runMain([]string{"--setup"}, strings.NewReader(in), &out, &errOut); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Could not list the models") {
		t.Errorf("stdout = %q", out.String())
	}
	b, _ := os.ReadFile(file)
	for _, want := range []string{`"provider": "openai"`, `"model": "typed"`, `"api_key_env": "LM_KEY"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("saved %s, want %s", b, want)
		}
	}
}

func TestSetupSavesNothingUnlessConfirmed(t *testing.T) {
	file, endpoint := setupHome(t)
	remote := "http://example.invalid/v1/chat/completions"
	for name, answers := range map[string][]string{
		"no":                   {"", endpoint, "1", "n"},
		"ends at provider":     nil,
		"ends at endpoint":     {"ollama"},
		"ends at key":          {"openai", remote},
		"ends at model":        {"", endpoint},
		"ends at confirmation": {"", endpoint, "1"},
		"unknown provider":     {"other", "", ""},
		"a key, not its name":  {"openai", remote, "sk-secret"},
		"remote without a key": {"openai", remote, "none"},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errOut strings.Builder
			if code := runMain([]string{"--setup"}, strings.NewReader(strings.Join(answers, "\n")), &out, &errOut); code != 1 {
				t.Errorf("code = %d, want 1", code)
			}
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Error("a config was saved")
			}
			if strings.Contains(errOut.String(), "sk-secret") {
				t.Errorf("stderr = %q echoes the key", errOut.String())
			}
			if name == "remote without a key" && !strings.Contains(out.String(), "warning:") {
				t.Errorf("stdout = %q, want the remote server pointed out", out.String())
			}
		})
	}
}

func TestSetupWritesThroughASymlink(t *testing.T) {
	file, endpoint := setupHome(t)
	dotfile := filepath.Join(filepath.Dir(filepath.Dir(file)), "dotfile.json")
	writeConfig(t, dotfile, `{}`)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotfile, file); err != nil {
		t.Fatal(err)
	}
	if out, err := answerSetup(t, "", endpoint, "1", "y"); err != nil {
		t.Fatalf("setup() = %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(dotfile); !strings.Contains(string(b), `"first"`) {
		t.Errorf("link target = %s", b)
	}
	if info, err := os.Lstat(file); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
}

func TestSetupLeavesAConfigItCannotReadAlone(t *testing.T) {
	for name, body := range map[string]string{"malformed": `{`, "wrong type": `{"model":5}`} {
		t.Run(name, func(t *testing.T) {
			file, _ := setupHome(t)
			writeConfig(t, file, body)
			if _, err := answerSetup(t); err == nil || !strings.Contains(err.Error(), file) {
				t.Errorf("setup() = %v, want the file named", err)
			}
		})
	}
	file, _ := setupHome(t)
	if err := os.MkdirAll(file, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := answerSetup(t); err == nil {
		t.Error("setup() = nil error when the config is a directory")
	}
	t.Setenv("METRON_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if _, err := answerSetup(t); err == nil {
		t.Error("setup() = nil error without a home directory")
	}
}

func TestSaveConfigFailures(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.json")
	writeConfig(t, file, "edited meanwhile")
	if err := saveConfig(file, []byte("as read"), nil); err == nil || !strings.Contains(err.Error(), "changed during setup") {
		t.Errorf("saveConfig() = %v, want the newer edit kept", err)
	}
	if err := saveConfig(filepath.Join(file, "sub", "config.json"), nil, nil); err == nil {
		t.Error("saveConfig() = nil error under a file")
	}
	if err := os.Mkdir(file+".new", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := saveConfig(file, []byte("edited meanwhile"), nil); err == nil {
		t.Error("saveConfig() = nil error when it cannot write")
	}
}

func TestSetupReplacesANullConfig(t *testing.T) {
	file, endpoint := setupHome(t)
	writeConfig(t, file, "null")
	if out, err := answerSetup(t, "", endpoint, "1", "y"); err != nil {
		t.Fatalf("setup() = %v\n%s", err, out)
	}
}

func TestSetupReportsAFailedSave(t *testing.T) {
	file, endpoint := setupHome(t)
	writeConfig(t, file, "{}")
	if err := os.Mkdir(file+".new", 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := answerSetup(t, "", endpoint, "1", "y"); err == nil || strings.Contains(out, "Saved.") {
		t.Fatalf("setup() = %v, output %q", err, out)
	}
}
