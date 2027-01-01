package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/ollama"
)

// clientOptions are the request settings for cfg. Replies stream to sink, or not
// at all if it is nil.
func clientOptions(cfg config.Config, sink io.Writer) llm.Options {
	// Validate has already accepted cfg.Think, so the error cannot occur here.
	think, _ := config.ThinkSetting(cfg.Think)
	return llm.Options{
		Temperature:     cfg.Temperature,
		TopP:            cfg.TopP,
		NumCtx:          cfg.NumCtx,
		MaxOutputTokens: cfg.MaxOutputTokens,
		Timeout:         time.Duration(cfg.TimeoutSeconds) * time.Second,
		Stream:          sink != nil,
		Sink:            sink,
		Think:           think,
	}
}

// modelCommand handles /model, which lists the model profiles or switches to
// one. It returns the config to carry on with, and whether input was for it.
func modelCommand(out io.Writer, input string, cfg config.Config, bot stepper, streamed bool) (config.Config, bool) {
	command, name, _ := strings.Cut(input, " ")
	r, ok := bot.(*recorder)
	if command != "/model" || !ok {
		return cfg, false
	}
	name = strings.TrimSpace(name)
	if name == "" {
		fmt.Fprintf(out, "Current model: %s\n", cfg.Model)
		for _, p := range cfg.ProfileNames() {
			fmt.Fprintf(out, "  /model %s  (%s)\n", p, cfg.ModelProfiles[p].Model)
		}
		return cfg, true
	}
	next, err := cfg.WithModelProfile(name)
	if err != nil {
		fmt.Fprintf(out, "\033[31mError: %v\033[0m\n", err)
		return cfg, true
	}
	var sink io.Writer
	if streamed {
		sink = out
	}
	if w := ollama.EndpointWarning(next.Endpoint); w != "" {
		fmt.Fprintf(out, "\033[33mwarning: %s\033[0m\n", w)
	}
	r.SetModel(newProvider(next, clientOptions(next, sink)), next.NumCtx, next.MaxOutputTokens)
	r.model = next.Model
	r.begin()
	fmt.Fprintf(out, "Now using %s, in a new conversation.\n", next.Model)
	return next, true
}
