package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ModelProfile is a named alternative to the configured model. Fields left out
// keep the main config's value.
type ModelProfile struct {
	Model           string `json:"model"`
	Provider        string `json:"provider,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	APIKeyEnv       string `json:"api_key_env,omitempty"`
	NumCtx          int    `json:"num_ctx,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
}

// ProfileNames lists the model profiles in order.
func (c Config) ProfileNames() []string {
	return slices.Sorted(maps.Keys(c.ModelProfiles))
}

// WithModelProfile returns c using the named profile. A profile that points at
// another server never inherits the API key: it was meant for the first one.
func (c Config) WithModelProfile(name string) (Config, error) {
	p, ok := c.ModelProfiles[name]
	if !ok {
		return c, fmt.Errorf("no model profile %q (have: %s)", name, strings.Join(c.ProfileNames(), ", "))
	}
	out := c
	out.Model = p.Model
	if p.Provider != "" && p.Provider != c.Provider {
		out.Provider, out.Endpoint, out.APIKeyEnv = p.Provider, "", ""
	}
	if p.Endpoint != "" && p.Endpoint != c.Endpoint {
		out.Endpoint, out.APIKeyEnv = p.Endpoint, ""
	}
	if p.APIKeyEnv != "" {
		out.APIKeyEnv = p.APIKeyEnv
	}
	if p.NumCtx != 0 {
		out.NumCtx = p.NumCtx
	}
	if p.MaxOutputTokens != 0 {
		out.MaxOutputTokens = p.MaxOutputTokens
	}
	check := out
	check.ModelProfiles = nil
	if err := check.Validate(); err != nil {
		return c, fmt.Errorf("model profile %q: %w", name, err)
	}
	return out, nil
}
