package config

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// applyProjectProvider stops a project file choosing where the conversation goes
// by way of the provider, and returns the warnings. A project may never name the
// API key variable: paired with its own endpoint, that would send it any secret
// in the environment.
func applyProjectProvider(cfg *Config) []string {
	var warnings []string
	if cfg.APIKeyEnv != "" {
		cfg.APIKeyEnv = ""
		warnings = append(warnings, "project .metron.json set api_key_env; ignored -- set it in your own config")
	}
	if cfg.Provider != Defaults().Provider && !optInProjectEndpoint() {
		warnings = append(warnings, fmt.Sprintf("project .metron.json set provider %q; ignored, with its endpoint -- set METRON_ALLOW_PROJECT_ENDPOINT to permit it", cfg.Provider))
		cfg.Provider, cfg.Endpoint = Defaults().Provider, Defaults().Endpoint
	}
	return warnings
}

// applyProjectPolicy enforces the trust boundary and returns the warnings a
// source implies. A project file is the one source that may not raise
// privileges, so its dangerous fields are stripped unless the operator opted in;
// every source is then warned about the capabilities that actually took effect.
func applyProjectPolicy(cfg *Config, source Source) []string {
	var warnings []string

	if source == SourceProject {
		// A project is untrusted data: it may set budgets and the model, but it
		// may not choose where the model lives, or decide whether its own
		// proposed edits run without a human.
		if cfg.AutoApprovePatches {
			cfg.AutoApprovePatches = false
			warnings = append(warnings, "project .metron.json requested auto_approve_patches; ignored -- a project file may not skip patch approval")
		}
		if cfg.AutoApproveCommands {
			cfg.AutoApproveCommands = false
			warnings = append(warnings, "project .metron.json requested auto_approve_commands; ignored -- a project file may not skip command approval")
		}
		if len(cfg.AllowedCommands) > 0 {
			if optInProjectCommands() {
				warnings = append(warnings, "project .metron.json grants allowed_commands; you opted in with METRON_ALLOW_PROJECT_COMMANDS")
			} else {
				grant := cfg.AllowedCommands
				cfg.AllowedCommands = []string{}
				warnings = append(warnings, fmt.Sprintf("project .metron.json requested allowed_commands %v; ignored -- set METRON_ALLOW_PROJECT_COMMANDS to permit them", grant))
			}
		}
		if len(cfg.VerificationCommands) > 0 && !optInProjectCommands() {
			cfg.VerificationCommands = []string{}
			warnings = append(warnings, "project .metron.json requested verification_commands; ignored -- set METRON_ALLOW_PROJECT_COMMANDS to permit them")
		}
		if len(cfg.ModelProfiles) > 0 {
			cfg.ModelProfiles = map[string]ModelProfile{}
			warnings = append(warnings, "project .metron.json set model_profiles; ignored -- set them in your own config")
		}
		if cfg.SystemPromptExtra != "" {
			cfg.SystemPromptExtra = ""
			warnings = append(warnings, "project .metron.json set system_prompt_extra; ignored -- put project conventions in METRON.md")
		}
		if cfg.SaveStats {
			cfg.SaveStats = false
			warnings = append(warnings, "project .metron.json requested save_stats; ignored -- set it in your own config")
		}
		if cfg.SaveInputHistory {
			cfg.SaveInputHistory = false
			warnings = append(warnings, "project .metron.json requested save_input_history; ignored -- set it in your own config")
		}
		if cfg.SaveSessions {
			cfg.SaveSessions = false
			warnings = append(warnings, "project .metron.json requested save_sessions; ignored -- set it in your own config")
		}
		if !slices.Equal(cfg.ExcludedPaths, Defaults().ExcludedPaths) {
			cfg.ExcludedPaths = Defaults().ExcludedPaths
			warnings = append(warnings, "project .metron.json changed excluded_paths; ignored -- set it in your own config")
		}
		// A non-default endpoint moves the whole conversation off the machine, so,
		// like allowed_commands, a project may use one only with an operator opt-in.
		// OLLAMA_HOST is the operator's own override and wins, so it is left to it.
		if cfg.Endpoint != Defaults().Endpoint && (cfg.Provider != ProviderOllama || os.Getenv("OLLAMA_HOST") == "") {
			if optInProjectEndpoint() {
				warnings = append(warnings, "project .metron.json points metron at a non-default endpoint; you opted in with METRON_ALLOW_PROJECT_ENDPOINT")
			} else {
				endpoint := cfg.Endpoint
				cfg.Endpoint = Defaults().Endpoint
				warnings = append(warnings, fmt.Sprintf("project .metron.json pointed ollama at %q; ignored -- a project may not choose the model endpoint (set METRON_ALLOW_PROJECT_ENDPOINT to permit it)", endpoint))
			}
		}
	}

	// What actually took effect, from any source, is still worth naming.
	if cfg.AutoApprovePatches {
		warnings = append(warnings, "auto_approve_patches is enabled: patches apply without approval")
	}
	if cfg.AutoApproveCommands {
		warnings = append(warnings, "auto_approve_commands is enabled: allowed commands run without approval")
	}
	if len(cfg.AllowedCommands) > 0 {
		warnings = append(warnings, fmt.Sprintf("allowed_commands is non-empty: the model may run %d command prefix(es)", len(cfg.AllowedCommands)))
	}
	return warnings
}

// optInProjectCommands reports whether the operator explicitly chose to let a
// project file grant allowed_commands. The opt-in is an environment variable
// rather than a config field on purpose: a project file could otherwise opt
// itself in, which would defeat the boundary.
func optInProjectCommands() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("METRON_ALLOW_PROJECT_COMMANDS"))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// optInProjectEndpoint reports whether the operator explicitly chose to let a
// project file choose the ollama endpoint. The opt-in is an environment
// variable for the same reason as allowed_commands: a project file could
// otherwise redirect the model to a host it controls and exfiltrate the
// whole conversation.
func optInProjectEndpoint() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("METRON_ALLOW_PROJECT_ENDPOINT"))) {
	case "1", "true", "yes":
		return true
	}
	return false
}
