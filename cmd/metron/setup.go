package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/ollama"
)

var errSetupStopped = errors.New("stopped; nothing was saved")

// setup asks how to reach a model and writes the answers to the operator's own
// config file. Every other setting in that file is kept.
func setup(ctx context.Context, in io.Reader, out io.Writer) error {
	path, err := config.UserFile()
	if err != nil {
		return err
	}
	// Write through a symlink, as dotfile managers use, instead of replacing it.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	settings := map[string]json.RawMessage{}
	before, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cfg := config.Defaults()
	if err == nil {
		if err := json.Unmarshal(before, &settings); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := json.Unmarshal(before, &cfg); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if settings == nil { // the file says null
			settings = map[string]json.RawMessage{}
		}
	}

	scanner := bufio.NewScanner(in)
	ask := func(question, current string) (string, error) {
		fmt.Fprintf(out, "%s [%s]: ", question, current)
		if !scanner.Scan() {
			return "", errSetupStopped
		}
		if answer := strings.TrimSpace(scanner.Text()); answer != "" {
			return answer, nil
		}
		return current, nil
	}

	previous := cfg.Provider
	if cfg.Provider, err = ask("Provider, ollama or openai (any compatible server)", cfg.Provider); err != nil {
		return err
	}
	if cfg.Provider != previous {
		cfg.APIKeyEnv = ""
		cfg.Endpoint = config.Defaults().Endpoint
		if cfg.Provider == config.ProviderOpenAI {
			cfg.Endpoint = "http://localhost:1234/v1/chat/completions"
		}
	}
	if cfg.Endpoint, err = ask("Chat endpoint", cfg.Endpoint); err != nil {
		return err
	}
	if cfg.Provider == config.ProviderOpenAI {
		current := cfg.APIKeyEnv
		if current == "" {
			current = "none"
		}
		if cfg.APIKeyEnv, err = ask("Environment variable that holds the API key", current); err != nil {
			return err
		}
		if cfg.APIKeyEnv == "none" {
			cfg.APIKeyEnv = ""
		}
	}
	// Checked before the endpoint is contacted, so a mistyped key name is not
	// used as one.
	if err := cfg.Validate(); err != nil {
		return err
	}
	if w := ollama.EndpointWarning(cfg.Endpoint); w != "" {
		fmt.Fprintf(out, "warning: %s\n", w)
	}

	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	names, err := newProvider(cfg, clientOptions(cfg, nil)).Models(listCtx)
	if err != nil {
		fmt.Fprintf(out, "Could not list the models (%v). You can still type a name.\n", err)
	}
	for i, name := range names {
		fmt.Fprintf(out, "  %d. %s\n", i+1, name)
	}
	if cfg.Model, err = ask("Model, by name or number", cfg.Model); err != nil {
		return err
	}
	if n, err := strconv.Atoi(cfg.Model); err == nil && n >= 1 && n <= len(names) {
		cfg.Model = names[n-1]
	}

	for key, value := range map[string]string{
		"provider": cfg.Provider, "endpoint": cfg.Endpoint, "model": cfg.Model, "api_key_env": cfg.APIKeyEnv,
	} {
		settings[key], _ = json.Marshal(value) // a string always encodes
	}
	data, _ := json.MarshalIndent(settings, "", "  ") // already valid JSON
	fmt.Fprintf(out, "\n%s will contain:\n%s\n", path, data)
	if answer, err := ask("Save it? y or n", "n"); err != nil || !strings.HasPrefix(strings.ToLower(answer), "y") {
		return errSetupStopped
	}
	if err := saveConfig(path, before, append(data, '\n')); err != nil {
		return err
	}
	fmt.Fprintln(out, "Saved. Check it with: metron --doctor --probe-tools")
	return nil
}

// saveConfig replaces the file in one step, unless it changed since it was read.
func saveConfig(path string, before, data []byte) error {
	if now, err := os.ReadFile(path); err == nil && !bytes.Equal(now, before) {
		return fmt.Errorf("%s changed during setup; nothing was saved", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
