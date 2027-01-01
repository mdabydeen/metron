package main

import (
	"context"
	"os"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/ollama"
	"github.com/mdabydeen/metron/openai"
)

// provider is what the CLI needs from a model API: chat, and a check for doctor.
type provider interface {
	agent.Chatter
	modelProber
	Models(context.Context) ([]string, error)
}

// newProvider builds the client for the configured API.
func newProvider(cfg config.Config, opts llm.Options) provider {
	if cfg.Provider != config.ProviderOpenAI {
		return ollama.NewClient(cfg.Endpoint, cfg.Model, opts)
	}
	if cfg.APIKeyEnv != "" {
		opts.APIKey = os.Getenv(cfg.APIKeyEnv)
	}
	return openai.NewClient(cfg.Endpoint, cfg.Model, opts)
}
