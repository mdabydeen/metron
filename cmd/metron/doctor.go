package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/ollama"
	"github.com/mdabydeen/metron/tools"
)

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
