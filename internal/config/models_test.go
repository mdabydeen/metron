package config

import (
	"strings"
	"testing"
)

func profiled(p ModelProfile) Config {
	cfg := Defaults()
	cfg.Provider, cfg.Endpoint, cfg.APIKeyEnv = ProviderOpenAI, openAIEndpoint, "FIRST_KEY"
	cfg.ModelProfiles = map[string]ModelProfile{"p": p}
	return cfg
}

func TestWithModelProfile(t *testing.T) {
	t.Setenv("FIRST_KEY", "k")
	t.Setenv("OTHER_KEY", "k")
	const other = "http://localhost:9/v1/chat/completions"
	for name, tc := range map[string]struct {
		p                       ModelProfile
		provider, endpoint, key string
		numCtx, maxOut          int
	}{
		"model only keeps the rest":    {ModelProfile{Model: "m"}, ProviderOpenAI, openAIEndpoint, "FIRST_KEY", 0, 0},
		"limits":                       {ModelProfile{Model: "m", NumCtx: 9000, MaxOutputTokens: 700}, ProviderOpenAI, openAIEndpoint, "FIRST_KEY", 9000, 700},
		"another server loses the key": {ModelProfile{Model: "m", Endpoint: other}, ProviderOpenAI, other, "", 0, 0},
		"another server, own key":      {ModelProfile{Model: "m", Endpoint: other, APIKeyEnv: "OTHER_KEY"}, ProviderOpenAI, other, "OTHER_KEY", 0, 0},
		"another provider":             {ModelProfile{Model: "m", Provider: ProviderOllama, Endpoint: "http://localhost:11434/api/chat"}, ProviderOllama, "http://localhost:11434/api/chat", "", 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			base := profiled(tc.p)
			got, err := base.WithModelProfile("p")
			if err != nil {
				t.Fatal(err)
			}
			if tc.numCtx == 0 {
				tc.numCtx, tc.maxOut = base.NumCtx, base.MaxOutputTokens
			}
			if got.Model != "m" || got.Provider != tc.provider || got.Endpoint != tc.endpoint || got.APIKeyEnv != tc.key ||
				got.NumCtx != tc.numCtx || got.MaxOutputTokens != tc.maxOut {
				t.Errorf("config = %+v", got)
			}
		})
	}
}

func TestModelProfilesAreValidated(t *testing.T) {
	t.Setenv("FIRST_KEY", "k")
	for want, p := range map[string]ModelProfile{
		"model must not be empty":    {},
		"endpoint must not be empty": {Model: "m", Provider: ProviderOllama},
	} {
		if err := profiled(p).Validate(); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), `"p"`) {
			t.Errorf("Validate() = %v, want %q for profile p", err, want)
		}
	}
	if _, err := profiled(ModelProfile{Model: "m"}).WithModelProfile("nope"); err == nil || !strings.Contains(err.Error(), "have: p") {
		t.Errorf("WithModelProfile(nope) = %v, want the known names", err)
	}
}

func TestProjectMayNotDefineModelProfiles(t *testing.T) {
	for _, asProject := range []bool{true, false} {
		res, err := loadProvider(t, asProject, `{"model_profiles":{"p":{"model":"m"}}}`)
		if err != nil {
			t.Fatal(err)
		}
		warned := strings.Contains(strings.Join(res.Warnings, "\n"), "model_profiles")
		if (len(res.Config.ModelProfiles) == 0) != asProject || warned != asProject {
			t.Errorf("project=%v: profiles %v, warnings %q", asProject, res.Config.ModelProfiles, res.Warnings)
		}
	}
}
