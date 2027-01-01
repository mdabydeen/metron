// Package config loads metron's settings from a JSON file, with defaults and
// environment overrides. Resolution order, lowest priority first:
//
//	built-in defaults  <  config file  <  environment variables
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mdabydeen/metron/internal/pathpolicy"
	"github.com/mdabydeen/metron/tools"
)

// Config is the full set of tunable settings. Every field maps to a value that
// was previously hard-coded, so a stock config file reproduces the old
// behaviour exactly.
type Config struct {
	// Connection
	// Provider is the API the endpoint speaks: "ollama", or "openai" for any
	// OpenAI-compatible server, such as llama.cpp, LM Studio or vLLM.
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
	// APIKeyEnv names the environment variable that holds the API key. The key
	// itself never goes in a config file.
	APIKeyEnv string `json:"api_key_env"`
	Model     string `json:"model"`
	// TimeoutSeconds bounds silence, not total generation time: a streamed
	// reply that keeps arriving is never cut off, however long it takes.
	TimeoutSeconds int  `json:"timeout_seconds"`
	Stream         bool `json:"stream"`

	// Sampling
	Temperature float64 `json:"temperature"`
	TopP        float64 `json:"top_p"`
	NumCtx      int     `json:"num_ctx"`
	// MaxOutputTokens is sent to Ollama as num_predict. Ollama otherwise
	// defaults to unlimited generation, which conflicts with metron's bounded
	// context and tool philosophy.
	MaxOutputTokens int `json:"max_output_tokens"`

	// Think controls reasoning on models that support it. "" -- the default --
	// sends nothing and leaves the model's own default in place. "off" and "on"
	// switch reasoning off and on; "low", "medium", "high" and "xhigh" grade it
	// for models that offer levels. Reasoning tokens count against
	// max_output_tokens, so a low budget with thinking on can leave no answer.
	Think string `json:"think"`

	// Agent loop
	MaxTurns           int `json:"max_turns"`
	CompactThreshold   int `json:"compact_threshold_bytes"`
	MaxHistoryMessages int `json:"max_history_messages"`

	// MaxRepeatedCalls ends a request once the same tool call has returned the
	// same result this many times. Zero turns it off.
	MaxRepeatedCalls int `json:"max_repeated_calls"`

	// MaxPromptTokens caps the prompt tokens one turn may spend across all its
	// model calls. Zero means no limit.
	MaxPromptTokens int `json:"max_prompt_tokens"`

	// Profile names the set of budgets to start from.
	Profile string `json:"profile"`

	// ModelProfiles are alternatives to switch to by name.
	ModelProfiles map[string]ModelProfile `json:"model_profiles"`

	// SystemPromptExtra is the operator's own addition to the system prompt.
	SystemPromptExtra string `json:"system_prompt_extra"`

	// InstructionsFile holds the project's conventions. Up to InstructionsBytes
	// of it are sent with every request. Zero turns it off.
	InstructionsFile  string `json:"instructions_file"`
	InstructionsBytes int    `json:"instructions_bytes"`

	// RepoMapTokens budgets a project summary sent with every request. Zero
	// turns it off.
	RepoMapTokens int `json:"repo_map_tokens"`

	// Tool budgets
	// MaxToolOutputBytes caps what any single tool result adds to the context.
	MaxToolOutputBytes int `json:"max_tool_output_bytes"`

	MaxSliceLines    int `json:"max_slice_lines"`
	MaxLineChars     int `json:"max_line_chars"`
	SearchMaxMatches int `json:"search_max_matches"`
	SearchMaxPerFile int `json:"search_max_per_file"`
	ListMaxEntries   int `json:"list_max_entries"`

	// Tools
	// DisabledTools names tools to withhold from the model. Their schemas are
	// then not sent at all, which is a saving on every request rather than only
	// on the turns that would have used them.
	DisabledTools []string `json:"disabled_tools"`

	// AllowedCommands is what run_command may execute, as argv prefixes:
	// "go test" permits `go test ./...` but not `go tool`. Empty -- the default
	// -- withdraws the tool entirely, so letting a model run anything at all is
	// a decision an operator makes rather than one they forget to unmake.
	AllowedCommands []string `json:"allowed_commands"`

	// PreToolHook is a program and its arguments, run before every tool call. It
	// can block the call. It always comes from the operator's own file.
	PreToolHook []string `json:"pre_tool_hook"`

	// VerificationCommands run after a request that changed files. Each must be
	// covered by AllowedCommands. When one fails the model gets up to
	// MaxRepairAttempts tries at fixing it.
	VerificationCommands []string `json:"verification_commands"`
	MaxRepairAttempts    int      `json:"max_repair_attempts"`

	// EditFormat picks how the model expresses a change: "diff" (apply_patch,
	// a unified diff) or "search_replace" (edit_file, an anchored quote).
	// Unified diffs need exact line numbers, which is the thing small models
	// most reliably get wrong; search_replace asks them to quote lines they
	// have already read instead.
	EditFormat string `json:"edit_format"`

	// ExcludedPaths are globs no tool may read, list, search or edit. A project
	// file may not change them: it could otherwise expose credential files.
	ExcludedPaths []string `json:"excluded_paths"`

	CommandTimeoutSeconds int `json:"command_timeout_seconds"`
	MaxCommandOutputBytes int `json:"max_command_output_bytes"`

	// Sessions. SaveSessions writes each conversation to .metron/sessions. The
	// limits bound one saved session and how many are kept, and for how long.
	SaveSessions      bool `json:"save_sessions"`
	SaveStats         bool `json:"save_stats"`
	SaveInputHistory  bool `json:"save_input_history"`
	SessionMaxBytes   int  `json:"session_max_bytes"`
	SessionMaxCount   int  `json:"session_max_count"`
	SessionMaxAgeDays int  `json:"session_max_age_days"`

	// Safety
	AutoApprovePatches  bool `json:"auto_approve_patches"`
	AutoApproveCommands bool `json:"auto_approve_commands"`
}

// The values provider accepts.
const (
	ProviderOllama = "ollama"
	ProviderOpenAI = "openai"
)

// Defaults returns the built-in configuration.
func Defaults() Config {
	return Config{
		Provider:           ProviderOllama,
		Endpoint:           "http://localhost:11434/api/chat",
		Model:              "qwen2.5-coder:32b",
		TimeoutSeconds:     180,
		Stream:             true,
		Temperature:        0.1,
		TopP:               0.95,
		NumCtx:             16384,
		MaxOutputTokens:    4096,
		Think:              "",
		MaxTurns:           10,
		CompactThreshold:   400,
		MaxHistoryMessages: 60,
		MaxToolOutputBytes: 8000,
		MaxSliceLines:      120,
		MaxLineChars:       500,
		SearchMaxMatches:   10,
		SearchMaxPerFile:   2,
		ListMaxEntries:     60,
		DisabledTools:      []string{},

		EditFormat:            tools.FormatDiff,
		InstructionsFile:      "METRON.md",
		InstructionsBytes:     2000,
		Profile:               ProfileStandard,
		ModelProfiles:         map[string]ModelProfile{},
		AllowedCommands:       []string{},
		VerificationCommands:  []string{},
		PreToolHook:           []string{},
		MaxRepairAttempts:     1,
		MaxRepeatedCalls:      3,
		ExcludedPaths:         pathpolicy.Defaults(),
		CommandTimeoutSeconds: 120,
		MaxCommandOutputBytes: 4000,

		AutoApprovePatches: false,
		SessionMaxBytes:    4 << 20,
		SessionMaxCount:    50,
		SessionMaxAgeDays:  30,
	}
}

// ProjectFile is the per-project configuration filename.
const ProjectFile = ".metron.json"

// Search returns the config file paths metron consults, highest priority
// first. METRON_CONFIG_DIR selects the base directory for the user config;
// otherwise the user's home directory is used.
func Search() []string {
	return SearchFrom("")
}

// SearchFrom is Search with an explicit project root. It is used by the CLI
// after it has resolved the enclosing repository, so starting metron in a
// nested package still finds the configuration stored at the repository root.
// An empty projectRoot preserves Search's current-working-directory behaviour.
func SearchFrom(projectRoot string) []string {
	if explicit := os.Getenv("METRON_CONFIG"); explicit != "" {
		return []string{explicit}
	}
	projectFile := ProjectFile
	if projectRoot != "" {
		projectFile = filepath.Join(projectRoot, ProjectFile)
	}
	paths := []string{projectFile}
	if path, err := UserFile(); err == nil {
		paths = append(paths, path)
	}
	return paths
}

// UserFile is the operator's own config file: the one METRON_CONFIG names, or
// else the one under METRON_CONFIG_DIR or the home directory.
func UserFile() (string, error) {
	if explicit := os.Getenv("METRON_CONFIG"); explicit != "" {
		return explicit, nil
	}
	dir := os.Getenv("METRON_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = home
	}
	return filepath.Join(dir, ".metron", "config.json"), nil
}

// Source names where the effective configuration came from. It is the axis the
// trust boundary turns on: a project's .metron.json is data the repository
// ships, so it must not be able to raise the privileges of the operator's own
// settings, whereas the operator's own file -- or a file METRON_CONFIG names --
// may.
type Source int

const (
	// SourceDefault means no config file was found; the built-in defaults apply.
	SourceDefault Source = iota
	// SourceProject is the repository's .metron.json.
	SourceProject
	// SourceUser is the operator's own configuration, under METRON_CONFIG_DIR or
	// the home directory.
	SourceUser
	// SourceExplicit is the file METRON_CONFIG points at, which the operator chose
	// and so may carry any capability.
	SourceExplicit
)

// Result is what configuration loading resolves: the effective settings, where
// they came from, and the operator-facing warnings that come with that source.
type Result struct {
	Config   Config
	Path     string
	Source   Source
	Warnings []string
}

// sourceForIndex classifies the winning search entry. A METRON_CONFIG file is
// always the sole entry, so an explicit file is trusted whole; otherwise the
// first entry is the project file and the second is the operator's.
func sourceForIndex(explicit bool, index int) Source {
	if explicit {
		return SourceExplicit
	}
	if index == 0 {
		return SourceProject
	}
	return SourceUser
}

// Load resolves the configuration: built-in defaults, overlaid with the first
// config file found, overlaid with the environment. The returned Result says
// where the settings came from and carries the operator-facing warnings that
// source implies.
//
// A file that exists but cannot be read or parsed is an error rather than a
// silent fallback -- a typo in a config file should not quietly change how the
// agent behaves. On error, the Result retains the attempted path, source, and
// any configuration values decoded before the failure for caller diagnostics.
func Load() (Result, error) {
	return LoadFrom("")
}

// LoadFrom resolves configuration like Load, but reads the project file from
// projectRoot. This keeps the package useful to callers that want cwd-based
// lookup while allowing the CLI to use the same repository root as its tools.
func LoadFrom(projectRoot string) (Result, error) {
	cfg := Defaults()
	result := Result{Config: cfg, Source: SourceDefault}

	// The search order is a trust order: the project file comes first so it can
	// customise the project, but that is exactly why it is the one we police.
	explicit := os.Getenv("METRON_CONFIG") != ""
	for index, path := range SearchFrom(projectRoot) {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		result.Path = path
		result.Source = sourceForIndex(explicit, index)
		if err != nil {
			return result, fmt.Errorf("read config %s: %w", path, err)
		}
		cfg = profileDefaults(data)
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			result.Config = cfg
			return result, fmt.Errorf("parse config %s: %w", path, err)
		}
		break
	}

	// Settled before the environment is read, because which variables apply
	// depends on the provider.
	var operatorExclusions []string
	if result.Source == SourceProject {
		result.Warnings = applyProjectProvider(&cfg)
		own, err := readOperatorPolicy()
		if err != nil {
			return result, err
		}
		if len(cfg.PreToolHook) > 0 {
			result.Warnings = append(result.Warnings, "project .metron.json set pre_tool_hook; ignored -- set it in your own config")
		}
		cfg.PreToolHook = own.PreToolHook
		operatorExclusions = own.ExcludedPaths
	}

	// The environment wins, so a one-off override needs no file edit. These are
	// operator-level and may set anything. They describe an Ollama server, so
	// they do not apply to another provider.
	if cfg.Provider == ProviderOllama {
		if v := os.Getenv("OLLAMA_HOST"); v != "" {
			cfg.Endpoint = v
		}
		if v := os.Getenv("OLLAMA_MODEL"); v != "" {
			cfg.Model = v
		}
	}

	// The trust boundary and the warnings it produces both belong to loading, so
	// they are settled here and handed to the caller rather than the REPL.
	result.Warnings = append(result.Warnings, applyProjectPolicy(&cfg, result.Source)...)
	if operatorExclusions != nil {
		cfg.ExcludedPaths = operatorExclusions
	}

	if err := cfg.Validate(); err != nil {
		result.Config = cfg
		return result, err
	}
	result.Config = cfg
	return result, nil
}

// maxSessionAgeDays keeps the limit well inside what a time.Duration can hold.
const maxSessionAgeDays = 3650

// Validate rejects settings that would make the agent misbehave rather than
// merely perform differently.
func (c Config) Validate() error {
	var problems []string
	if strings.TrimSpace(c.Endpoint) == "" {
		problems = append(problems, "endpoint must not be empty")
	}
	if strings.TrimSpace(c.Model) == "" {
		problems = append(problems, "model must not be empty")
	}
	problems = append(problems, c.providerProblems()...)
	if p := c.hookProblem(); p != "" {
		problems = append(problems, p)
	}
	if !slices.Contains(budgetProfiles, c.Profile) {
		problems = append(problems, fmt.Sprintf("profile must be one of %s (got %q)", strings.Join(budgetProfiles, ", "), c.Profile))
	}
	for _, name := range c.ProfileNames() {
		if _, err := c.WithModelProfile(name); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if c.SessionMaxAgeDays > maxSessionAgeDays {
		problems = append(problems, fmt.Sprintf("session_max_age_days must be <= %d (got %d)", maxSessionAgeDays, c.SessionMaxAgeDays))
	}
	for _, check := range []struct {
		name string
		val  int
	}{
		{"timeout_seconds", c.TimeoutSeconds},
		{"num_ctx", c.NumCtx},
		{"max_output_tokens", c.MaxOutputTokens},
		{"max_turns", c.MaxTurns},
		{"compact_threshold_bytes", c.CompactThreshold},
		{"max_history_messages", c.MaxHistoryMessages},
		{"max_tool_output_bytes", c.MaxToolOutputBytes},
		{"max_slice_lines", c.MaxSliceLines},
		{"max_line_chars", c.MaxLineChars},
		{"search_max_matches", c.SearchMaxMatches},
		{"search_max_per_file", c.SearchMaxPerFile},
		{"list_max_entries", c.ListMaxEntries},
		{"command_timeout_seconds", c.CommandTimeoutSeconds},
		{"max_command_output_bytes", c.MaxCommandOutputBytes},
		{"session_max_bytes", c.SessionMaxBytes},
		{"session_max_count", c.SessionMaxCount},
		{"session_max_age_days", c.SessionMaxAgeDays},
	} {
		if check.val <= 0 {
			problems = append(problems, fmt.Sprintf("%s must be > 0 (got %d)", check.name, check.val))
		}
	}
	if c.MaxPromptTokens < 0 {
		problems = append(problems, fmt.Sprintf("max_prompt_tokens must be >= 0 (got %d)", c.MaxPromptTokens))
	}
	if c.InstructionsBytes < 0 {
		problems = append(problems, fmt.Sprintf("instructions_bytes must be >= 0 (got %d)", c.InstructionsBytes))
	}
	if c.RepoMapTokens < 0 {
		problems = append(problems, fmt.Sprintf("repo_map_tokens must be >= 0 (got %d)", c.RepoMapTokens))
	}
	if _, err := ThinkSetting(c.Think); err != nil {
		problems = append(problems, err.Error())
	}
	if c.Temperature < 0 {
		problems = append(problems, fmt.Sprintf("temperature must be >= 0 (got %v)", c.Temperature))
	}
	if c.TopP <= 0 || c.TopP > 1 {
		problems = append(problems, fmt.Sprintf("top_p must be in (0, 1] (got %v)", c.TopP))
	}
	// A typo here would silently leave a tool enabled, which is the opposite of
	// what the operator asked for -- so it is an error, like an unknown key.
	for _, name := range c.DisabledTools {
		if !slices.Contains(tools.ToolNames, name) {
			problems = append(problems, fmt.Sprintf("disabled_tools: unknown tool %q (known: %s)",
				name, strings.Join(tools.ToolNames, ", ")))
		}
	}
	if err := pathpolicy.Validate(c.ExcludedPaths); err != nil {
		problems = append(problems, err.Error())
	}
	if !slices.Contains(tools.EditFormats, c.EditFormat) {
		problems = append(problems, fmt.Sprintf("edit_format must be one of %s (got %q)",
			strings.Join(tools.EditFormats, ", "), c.EditFormat))
	}
	// A blank entry would match every argv prefix of length zero -- that is, all
	// of them -- turning a typo into "run anything".
	if c.MaxRepeatedCalls < 0 || c.MaxRepeatedCalls == 1 {
		problems = append(problems, fmt.Sprintf("max_repeated_calls must be 0 or at least 2 (got %d)", c.MaxRepeatedCalls))
	}
	if c.MaxRepairAttempts < 0 {
		problems = append(problems, "max_repair_attempts must be >= 0")
	}
	allowed := tools.Env{Allowed: tools.ParseAllowlist(c.AllowedCommands)}
	for _, cmd := range c.VerificationCommands {
		if strings.ContainsAny(cmd, "\r\n") || !allowed.Allows(strings.Fields(cmd)) {
			problems = append(problems, fmt.Sprintf("verification_commands: %q is not covered by allowed_commands", cmd))
		}
	}
	for i, cmd := range c.AllowedCommands {
		if strings.TrimSpace(cmd) == "" {
			problems = append(problems, fmt.Sprintf("allowed_commands[%d] must not be empty", i))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid config: %s", strings.Join(problems, "; "))
	}
	return nil
}

// providerProblems checks the settings that depend on the provider.
func (c Config) providerProblems() []string {
	var problems []string
	switch c.Provider {
	case ProviderOllama:
	case ProviderOpenAI:
		if u, err := url.Parse(c.Endpoint); err != nil || !strings.HasSuffix(u.Path, "/chat/completions") {
			problems = append(problems, fmt.Sprintf("provider openai needs an endpoint ending in /chat/completions (got %q)", c.Endpoint))
		}
		if c.Think != "" {
			problems = append(problems, "think works only with provider ollama")
		}
	default:
		problems = append(problems, fmt.Sprintf("provider must be ollama or openai (got %q)", c.Provider))
	}
	// The value is not echoed, in case someone put the key itself here.
	if c.APIKeyEnv != "" && os.Getenv(c.APIKeyEnv) == "" {
		problems = append(problems, "api_key_env names an environment variable that is not set")
	}
	return problems
}

// thinkLevels are the think values metron accepts, besides "" for the model's
// default. Whether a particular model accepts a particular level is the
// server's call; doctor reports it when the model advertises no thinking.
var thinkLevels = []string{"low", "medium", "high", "xhigh"}

// ThinkSetting converts the configured think value into what Ollama's think
// field takes: nil to omit it, a bool for "on"/"off", or the level name.
func ThinkSetting(value string) (any, error) {
	switch v := strings.ToLower(strings.TrimSpace(value)); {
	case v == "":
		return nil, nil
	case v == "off":
		return false, nil
	case v == "on":
		return true, nil
	case slices.Contains(thinkLevels, v):
		return v, nil
	default:
		return nil, fmt.Errorf(`think must be "", "off", "on", or one of %s (got %q)`,
			strings.Join(thinkLevels, ", "), value)
	}
}
