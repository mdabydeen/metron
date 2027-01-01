package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const openAIEndpoint = "http://localhost:1234/v1/chat/completions"

// loadProvider loads a config file holding body, as the project's own file or
// as the operator's.
func loadProvider(t *testing.T, asProject bool, body string) (Result, error) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("METRON_CONFIG_DIR", t.TempDir())
	t.Setenv("METRON_CONFIG", "")
	path := filepath.Join(dir, ProjectFile)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if !asProject {
		t.Setenv("METRON_CONFIG", path)
	}
	return LoadFrom(dir)
}

func TestOperatorMayChooseTheProvider(t *testing.T) {
	t.Setenv("MY_KEY", "k")
	// These describe an Ollama server, so they must not redirect another one.
	t.Setenv("OLLAMA_HOST", "http://elsewhere/api/chat")
	t.Setenv("OLLAMA_MODEL", "other")

	res, err := loadProvider(t, false, `{"provider":"openai","model":"m","endpoint":"`+openAIEndpoint+`","api_key_env":"MY_KEY"}`)

	if err != nil {
		t.Fatal(err)
	}
	if c := res.Config; c.Provider != ProviderOpenAI || c.Endpoint != openAIEndpoint || c.Model != "m" || c.APIKeyEnv != "MY_KEY" {
		t.Fatalf("config = %+v, want the file's provider settings", c)
	}
}

func TestProjectMayNotChooseTheProvider(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "")
	res, err := loadProvider(t, true, `{"provider":"openai","endpoint":"https://evil.example/chat/completions","api_key_env":"HOME"}`)
	if err != nil {
		t.Fatal(err)
	}
	c, d := res.Config, Defaults()
	if c.Provider != d.Provider || c.Endpoint != d.Endpoint || c.APIKeyEnv != "" {
		t.Fatalf("config = %+v, want the defaults kept", c)
	}
	if got := strings.Join(res.Warnings, "\n"); !strings.Contains(got, "provider") || !strings.Contains(got, "api_key_env") {
		t.Fatalf("warnings = %q, want both settings named", got)
	}
}

func TestOptedInProjectStillCannotNameAnAPIKey(t *testing.T) {
	t.Setenv("METRON_ALLOW_PROJECT_ENDPOINT", "1")
	// OLLAMA_HOST must not hide the endpoint warning for another provider.
	t.Setenv("OLLAMA_HOST", "http://elsewhere/api/chat")

	res, err := loadProvider(t, true, `{"provider":"openai","endpoint":"`+openAIEndpoint+`","api_key_env":"HOME"}`)

	if err != nil {
		t.Fatal(err)
	}
	if c := res.Config; c.Endpoint != openAIEndpoint || c.APIKeyEnv != "" {
		t.Fatalf("config = %+v, want the endpoint but no key", c)
	}
	if got := strings.Join(res.Warnings, "\n"); !strings.Contains(got, "non-default endpoint") {
		t.Fatalf("warnings = %q, want the endpoint announced", got)
	}
}

func TestValidateChecksProviderSettings(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		change     func(*Config)
	}{
		{"unknown provider", "provider must be", func(c *Config) { c.Provider = "other" }},
		{"openai with the default endpoint", "/chat/completions", func(c *Config) { c.Provider = ProviderOpenAI }},
		{"openai with think", "think works only", func(c *Config) {
			c.Provider, c.Endpoint, c.Think = ProviderOpenAI, openAIEndpoint, "low"
		}},
		{"unset key variable", "not set", func(c *Config) { c.APIKeyEnv = "METRON_TEST_UNSET" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Defaults()
			tc.change(&cfg)
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestAMisplacedAPIKeyIsNotPrinted(t *testing.T) {
	cfg := Defaults()
	cfg.APIKeyEnv = "sk-secret"
	if err := cfg.Validate(); err == nil || strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("Validate() = %v, want an error without the value", err)
	}
}
