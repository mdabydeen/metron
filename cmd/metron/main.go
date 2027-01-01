package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/mdabydeen/metron/agent"
	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/ollama"
	"github.com/mdabydeen/metron/tools"
)

const helpText = `Commands:
  /help    show this message
  /config  show the active settings and where they came from
  /reset   clear the conversation history (keeps the system prompt)
  /history show how much conversation is being carried
  /budget  show the per-turn token limit; /budget 8000 sets it, /budget off removes it
  /map     rebuild the repo map, keeping the conversation
  /tags    rebuild the ctags symbol index for the current directory
  /exit    quit (also: exit, quit, Ctrl-D)

Anything else is sent to the model. It can only see your code through
list_files, find_symbol, search_text and view_slice, and can only change it through
apply_patch, which shows you the diff and waits for your approval.

Ctrl-C cancels a reply in progress; at an idle prompt it quits.`

// stepper is the agent behaviour the REPL depends on.
type stepper interface {
	Step(ctx context.Context, userPrompt string) (string, error)
	Reset()
	HistorySize() (messages, bytes int)
	LastUsage() (llm.Usage, int)
	AdvertisedTools() (names []string, schemaBytes int)
	RefreshMap() string
	TokenBudget() (limit, next int)
	SetTokenBudget(limit int)
}

// exit is indirected so tests can exercise main without killing the process.
var exit = os.Exit

// version is stamped at build time; see the Makefile.
var version = "dev"

func main() {
	exit(runMain(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// flags is the command line. metron is a REPL first, so every flag here exists
// to make the same agent usable from a script.
type flags struct {
	prompt      string
	yes         bool
	doctor      bool
	showVersion bool
}

// parseFlags reads the command line. It reports ok=false when the process
// should stop -- for -h, which is not an error, and for a bad flag, which is.
func parseFlags(args []string, errOut io.Writer) (f flags, code int, ok bool) {
	fs := flag.NewFlagSet("metron", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&f.prompt, "p", "", "run one request non-interactively and exit")
	fs.StringVar(&f.prompt, "prompt", "", "run one request non-interactively and exit")
	fs.BoolVar(&f.yes, "yes", false, "apply patches without asking (required by -p to edit files)")
	fs.BoolVar(&f.doctor, "doctor", false, "check configuration, dependencies, endpoint and model, then exit")
	fs.BoolVar(&f.showVersion, "version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(errOut, "usage: metron [flags]\n\nRun from the root of the repository you want to work on.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return f, 0, false
		}
		return f, 2, false
	}
	return f, 0, true
}

// runMain wires up config, client and agent, then hands control to the REPL.
// It returns the process exit code.
func runMain(args []string, in io.Reader, out, errOut io.Writer) int {
	f, code, ok := parseFlags(args, errOut)
	if !ok {
		return code
	}
	if f.showVersion {
		fmt.Fprintf(out, "metron %s\n", version)
		return 0
	}

	// Resolve the project once and use it for both configuration and tools.
	// Otherwise a launch from pkg/deep would operate on the repository root but
	// silently ignore the .metron.json stored there.
	projectRoot := tools.NewEnv(tools.DefaultBudgets()).Root
	res, err := config.LoadFrom(projectRoot)
	if err != nil {
		fmt.Fprintf(errOut, "\033[31mconfig error: %v\033[0m\n", err)
		return 1
	}
	cfg := res.Config
	path := res.Path

	// Validate has already accepted cfg.Think, so the error cannot occur here.
	think, _ := config.ThinkSetting(cfg.Think)
	clientOpts := llm.Options{
		Temperature:     cfg.Temperature,
		TopP:            cfg.TopP,
		NumCtx:          cfg.NumCtx,
		MaxOutputTokens: cfg.MaxOutputTokens,
		Timeout:         time.Duration(cfg.TimeoutSeconds) * time.Second,
		Stream:          cfg.Stream,
		Think:           think,
	}
	// One-shot mode wants exactly one clean answer on stdout, so it never
	// streams; there is no reader watching it arrive.
	streamed := cfg.Stream && f.prompt == ""
	if streamed {
		clientOpts.Sink = out
	} else {
		clientOpts.Stream = false
	}
	client := newProvider(cfg, clientOpts)

	// One scanner serves both the REPL and the patch prompt. Two would race for
	// the same stdin and the second would lose whatever the first had buffered.
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), maxInputLine)

	// One Env, shared by the agent and by /tags, so both agree on which
	// project they are pointed at.
	env := tools.Env{Root: projectRoot, Budgets: tools.Budgets{
		MaxToolOutputBytes: cfg.MaxToolOutputBytes,

		MaxSliceLines:    cfg.MaxSliceLines,
		MaxLineChars:     cfg.MaxLineChars,
		SearchMaxMatches: cfg.SearchMaxMatches,
		SearchMaxPerFile: cfg.SearchMaxPerFile,
		ListMaxEntries:   cfg.ListMaxEntries,

		CommandTimeout:        time.Duration(cfg.CommandTimeoutSeconds) * time.Second,
		MaxCommandOutputBytes: cfg.MaxCommandOutputBytes,
	}}
	env.Allowed = tools.ParseAllowlist(cfg.AllowedCommands)
	env.EditFormat = cfg.EditFormat
	env.ExcludedPaths = cfg.ExcludedPaths
	if f.doctor {
		return runDoctor(context.Background(), out, errOut, cfg, path, res.Warnings, env, client)
	}
	// The local model is what keeps the conversation on the machine. A config
	// that points elsewhere is a data-exfiltration surface, so say so on stderr:
	// the operator, not the model, should know the prompt history leaves home.
	if w := ollama.EndpointWarning(cfg.Endpoint); w != "" {
		fmt.Fprintf(errOut, "\033[33mwarning: %s\033[0m\n", w)
	}
	// A capability a config enabled -- or a project file tried to -- concerns the
	// operator as much as a non-loopback endpoint does, so say so on stderr too.
	writeCapabilityWarnings(errOut, res.Warnings, path, true)
	opts := agent.Options{
		MaxTurns:             cfg.MaxTurns,
		CompactThreshold:     cfg.CompactThreshold,
		MaxHistoryMessages:   cfg.MaxHistoryMessages,
		RepoMapTokens:        cfg.RepoMapTokens,
		ContextWindow:        cfg.NumCtx,
		ReservedOutputTokens: cfg.MaxOutputTokens,
		MaxPromptTokens:      cfg.MaxPromptTokens,
		Env:                  env,
		DisabledTools:        cfg.DisabledTools,
		Progress:             out,
	}
	// The approval decision is ordered so the one-shot contract is absolute:
	// without --yes and nobody at the keyboard, patches are refused no matter what
	// the config says. --yes is the only override, and a config may auto-approve
	// only in the interactive case where an operator is present to be told about it.
	switch {
	case f.yes:
		// nil approver: --yes is the explicit scripted override in any mode.
	case f.prompt != "":
		// One-shot without --yes: fail closed rather than block or edit unattended.
		opts.Approve = func(string, string) bool { return false }
		opts.Progress = errOut
	case cfg.AutoApprovePatches:
		// Interactive, config opted in: apply without prompting.
	default:
		opts.Approve = func(kind, preview string) bool { return approve(out, scanner, kind, preview) }
	}
	bot := agent.New(client, opts)

	if f.prompt != "" {
		return oneShot(context.Background(), out, errOut, env, bot, f.prompt)
	}

	run(context.Background(), scanner, out, cfg, path, env, bot, streamed)
	return 0
}

type modelProber interface {
	Probe(context.Context) (llm.ModelInfo, error)
}

// runDoctor checks everything needed for a useful first run without loading a
// model or changing the project. Its exit code makes it usable as a setup and
// CI health check, while the line-oriented output stays easy to diagnose.
func runDoctor(ctx context.Context, out, errOut io.Writer, cfg config.Config, cfgPath string, capWarnings []string, env tools.Env, prober modelProber) int {
	if cfgPath == "" {
		cfgPath = "built-in defaults"
	}
	fmt.Fprintf(out, "project: ok (%s)\n", env.Root)
	fmt.Fprintf(out, "config: ok (%s)\n", cfgPath)

	// A non-loopback endpoint keeps the conversation off the machine, which the
	// operator -- not the model -- should know about. It is not a failing check,
	// so it lands on stderr like the runtime notice rather than on the
	// line-oriented stdout above.
	if w := ollama.EndpointWarning(cfg.Endpoint); w != "" {
		fmt.Fprintf(errOut, "%s\n", w)
	}
	// The capabilities a config enabled -- or a project file tried to -- are part
	// of a first-run diagnosis, so they land here alongside the endpoint notice.
	writeCapabilityWarnings(errOut, capWarnings, cfgPath, false)

	ready := true
	warnings := env.Preflight()
	if len(warnings) == 0 {
		fmt.Fprintln(out, "tools: ok")
	} else {
		ready = false
		for _, warning := range warnings {
			fmt.Fprintf(out, "tools: fail (%s)\n", warning)
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := prober.Probe(probeCtx)
	if err != nil {
		ready = false
		fmt.Fprintf(out, "%s: fail (%v)\n", cfg.Provider, err)
	} else if info.ToolSupportUnknown {
		fmt.Fprintf(out, "%s: ok (%s, model %s is available; this API does not say whether it supports tools)\n",
			cfg.Provider, cfg.Endpoint, cfg.Model)
	} else if !info.Supports("tools") {
		ready = false
		fmt.Fprintf(out, "%s: fail (model %q does not advertise tool support)\n", cfg.Provider, cfg.Model)
	} else {
		fmt.Fprintf(out, "%s: ok (%s, model %s supports tools)\n", cfg.Provider, cfg.Endpoint, cfg.Model)
		// A think setting the model cannot honour is not fatal -- Ollama may
		// ignore it -- but the operator asked for something that is not happening.
		if cfg.Think != "" && !info.Supports("thinking") {
			fmt.Fprintf(errOut, "think %q is set, but model %s does not advertise thinking; the setting has no effect\n", cfg.Think, cfg.Model)
		}
	}

	if !ready {
		fmt.Fprintln(out, "doctor: issues found")
		return 1
	}
	fmt.Fprintln(out, "doctor: ready")
	return 0
}

// writeCapabilityWarnings keeps the operator-facing capability notices
// consistent between startup and --doctor. The loader supplies the warning
// text, while the CLI knows the selected path and adds it so an operator can
// distinguish a trusted config from a project's attempted privilege increase.
func writeCapabilityWarnings(out io.Writer, warnings []string, cfgPath string, color bool) {
	source := cfgPath
	if source == "" {
		source = "built-in defaults"
	}
	for _, warning := range warnings {
		warning = fmt.Sprintf("%s (source: %s)", warning, source)
		if color {
			fmt.Fprintf(out, "\033[33mwarning: %s\033[0m\n", warning)
		} else {
			fmt.Fprintf(out, "warning: %s\n", warning)
		}
	}
}

// oneShot runs a single request and prints only the answer on stdout, so
// `metron -p ... 2>/dev/null` is pipeable. Progress and warnings go to stderr.
func oneShot(ctx context.Context, out, errOut io.Writer, env tools.Env, bot stepper, prompt string) int {
	for _, w := range env.Preflight() {
		fmt.Fprintf(errOut, "warning: %s\n", w)
	}
	resp, err := step(ctx, bot, prompt)
	if err != nil {
		fmt.Fprintf(errOut, "error: %v\n", err)
		return 1
	}
	fmt.Fprintln(out, resp)
	return 0
}

// maxInputLine lets a pasted diff or a long request through; the scanner
// default of 64KB silently ends the session on anything larger.
const maxInputLine = 1 << 20

// approvalWording is what the prompt says for each kind of effect. A command is
// not a patch: the operator is being asked to let something execute, not to
// accept an edit, and the prompt should not blur the two.
var approvalWording = map[string]struct{ heading, question, refusal string }{
	"patch":   {"Proposed patch", "Apply this patch?", "Patch not applied."},
	"command": {"Proposed command", "Run this command?", "Command not run."},
}

// approve shows what the model wants to do and waits for a yes. It reads from
// the REPL's own scanner, so a queued line is consumed here rather than being
// mistaken for the next request. EOF answers no: an operator who is gone has
// not consented.
func approve(out io.Writer, scanner *bufio.Scanner, kind, preview string) bool {
	w, ok := approvalWording[kind]
	if !ok {
		w = struct{ heading, question, refusal string }{"Proposed action", "Allow this?", "Not allowed."}
	}
	fmt.Fprintf(out, "\n\033[1m%s:\033[0m\n%s\n", w.heading, strings.TrimRight(preview, "\n"))
	fmt.Fprintf(out, "\033[1;33m%s [y/N] \033[0m", w.question)
	if !scanner.Scan() {
		fmt.Fprintf(out, "\nNo input; %s\n", strings.ToLower(w.refusal))
		return false
	}
	switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
	case "y", "yes":
		return true
	default:
		fmt.Fprintln(out, w.refusal)
		return false
	}
}

// run is the REPL: one Step per line of input until EOF or an exit command.
// streamed tells run that replies already reached out as they arrived, so it
// must not print them a second time. It is a parameter rather than a read of
// cfg.Stream because the caller is what actually wires the client's sink.
func run(ctx context.Context, scanner *bufio.Scanner, out io.Writer, cfg config.Config, cfgPath string, env tools.Env, bot stepper, streamed bool) {
	fmt.Fprintf(out, "\033[1;36m=== metron (model: %s) ===\033[0m\n", cfg.Model)
	fmt.Fprintln(out, "Context-disciplined terminal coder. /help for commands, /exit to quit.")
	if cfgPath != "" {
		fmt.Fprintf(out, "config: %s\n", cfgPath)
	}
	for _, w := range env.Preflight() {
		fmt.Fprintf(out, "\033[33mwarning: %s\033[0m\n", w)
	}

	for {
		fmt.Fprint(out, "\n\033[1;32mmetron > \033[0m")
		if !scanner.Scan() {
			return
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if done := command(out, input, cfg, cfgPath, env, bot); done {
			return
		}
		if strings.HasPrefix(input, "/") {
			continue
		}

		if streamed {
			// The reply arrives through the client's sink, so open the styled
			// block here and let the text land inside it.
			fmt.Fprint(out, "\n\033[1m")
		}
		resp, err := step(ctx, bot, input)
		if streamed {
			fmt.Fprint(out, "\033[0m")
		}
		if errors.Is(err, context.Canceled) {
			fmt.Fprintf(out, "\n\033[33mcancelled\033[0m\n")
			continue
		}
		if err != nil {
			fmt.Fprintf(out, "\033[31mError: %v\033[0m\n", err)
			continue
		}

		if streamed {
			// Already printed as it arrived; reprinting would double it.
			fmt.Fprintln(out)
		} else {
			fmt.Fprintf(out, "\n\033[1m%s\033[0m\n", resp)
		}
		reportUsage(out, bot, cfg.NumCtx)
	}
}

// contextPressure is the share of the requested context window at which the
// prompt is close enough to the ceiling to be worth saying out loud.
const contextPressure = 0.8

// reportUsage prints what the turn cost. Token discipline is metron's whole
// premise, and an unmeasured budget is an aspiration rather than a constraint.
func reportUsage(out io.Writer, bot stepper, numCtx int) {
	usage, calls := bot.LastUsage()
	if usage.PromptTokens == 0 && usage.GenTokens == 0 {
		return // the server did not report counts; say nothing rather than "0"
	}
	fmt.Fprintf(out, "\033[2m[%d prompt / %d generated tokens · %d tool calls]\033[0m\n",
		usage.PromptTokens, usage.GenTokens, calls)
	if numCtx > 0 && float64(usage.PromptTokens) > float64(numCtx)*contextPressure {
		fmt.Fprintf(out, "\033[33mwarning: prompt used %d of %d context tokens - /reset to reclaim it\033[0m\n",
			usage.PromptTokens, numCtx)
	}
}

// step runs one turn under a context that Ctrl-C cancels, so an operator can
// abandon a slow local generation without losing the session.
//
// The handler is installed only for the duration of the turn. At an idle prompt
// the default handler is back in place, so a second Ctrl-C quits -- which is
// what pressing it at an empty prompt should do.
func step(ctx context.Context, bot stepper, input string) (string, error) {
	turnCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-sigs:
			cancel()
		case <-done:
		}
	}()

	return bot.Step(turnCtx, input)
}

// command handles the REPL's own directives. It reports whether the REPL
// should stop; non-command input is left for the model.
func command(out io.Writer, input string, cfg config.Config, cfgPath string, env tools.Env, bot stepper) (quit bool) {
	switch input {
	case "exit", "quit", "/exit", "/quit":
		return true
	case "/help":
		fmt.Fprintln(out, helpText)
	case "/config":
		showConfig(out, cfg, cfgPath, bot)
	case "/reset":
		bot.Reset()
		fmt.Fprintln(out, "Conversation history cleared.")
	case "/history":
		msgs, bytes := bot.HistorySize()
		fmt.Fprintf(out, "history: %d messages, ~%d bytes (budget: %d messages; /reset clears it)\n",
			msgs, bytes, cfg.MaxHistoryMessages)
	case "/map":
		fmt.Fprintln(out, bot.RefreshMap())
	case "/tags":
		if err := env.RebuildTags(); err != nil {
			fmt.Fprintf(out, "\033[31mError: %v\033[0m\n", err)
			break
		}
		fmt.Fprintln(out, "Symbol index rebuilt.")
	default:
		if arg, ok := strings.CutPrefix(input, "/budget"); ok && (arg == "" || arg[0] == ' ') {
			budgetCommand(out, strings.TrimSpace(arg), bot)
			break
		}
		if strings.HasPrefix(input, "/") {
			fmt.Fprintf(out, "Unknown command %q. Try /help.\n", input)
		}
	}
	return false
}

// bytesPerToken is a rough conversion for reporting schema cost. Tokenisation
// is model-specific and metron does not ship a tokeniser, so the figure is
// labelled as an estimate rather than presented as a count.
const bytesPerToken = 4

// showConfig prints the effective settings, so an operator can tell at a glance
// which file (if any) is in play and what the budgets actually are.
//
// The advertised tool set is part of that picture: their schemas are sent with
// every single request, so they are a standing cost, and which tools are
// present depends on what is installed.
func showConfig(out io.Writer, cfg config.Config, cfgPath string, bot stepper) {
	source := cfgPath
	if source == "" {
		source = "built-in defaults (no config file found)"
	}
	fmt.Fprintf(out, "source: %s\n", source)

	names, schemaBytes := bot.AdvertisedTools()
	if len(names) == 0 {
		fmt.Fprintln(out, "tools: none advertised")
	} else {
		fmt.Fprintf(out, "tools: %s (%d schema bytes, ~%d tokens per request)\n",
			strings.Join(names, ", "), schemaBytes, schemaBytes/bytesPerToken)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		fmt.Fprintf(out, "\033[31mError: %v\033[0m\n", err)
	}
}
