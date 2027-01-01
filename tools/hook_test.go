package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hookEnv is an Env whose hook is a shell script.
func hookEnv(t *testing.T, script string) Env {
	t.Helper()
	workdir(t)
	path := filepath.Join(t.TempDir(), "my hook") // a space must not split it
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := defaultEnv(t)
	env.Hook = []string{path, "first arg"}
	return env
}

func TestTheHookDecidesFromTheCall(t *testing.T) {
	env := hookEnv(t, `[ "$1" = "first arg" ] || exit 3
case "$(cat)" in *'"path":"go.mod"'*) echo "go.mod is managed by hand" >&2; exit 1;; esac`)
	if got := env.Blocked(t.Context(), ToolEditFile, map[string]any{"path": "a.go"}); got != "" {
		t.Errorf("allowed call = %q", got)
	}
	got := env.Blocked(t.Context(), ToolEditFile, map[string]any{"path": "go.mod"})
	if !strings.Contains(got, "edit_file call was blocked") || !strings.Contains(got, "go.mod is managed by hand") {
		t.Errorf("blocked call = %q", got)
	}
}

func TestAHookThatFailsBlocks(t *testing.T) {
	missing := defaultEnv(t)
	missing.Hook = []string{filepath.Join(t.TempDir(), "gone")}
	silent := hookEnv(t, "exit 7")
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for name, got := range map[string]string{
		"missing":   missing.Blocked(t.Context(), "x", nil),
		"silent":    silent.Blocked(t.Context(), "x", nil),
		"cancelled": hookEnv(t, "exit 0").Blocked(cancelled, "x", nil),
		"bad args":  silent.Blocked(t.Context(), "x", map[string]any{"c": make(chan int)}),
	} {
		if !strings.Contains(got, "was blocked") {
			t.Errorf("%s: %q, want the call blocked", name, got)
		}
	}
	if got := (Env{}).Blocked(t.Context(), "x", nil); got != "" {
		t.Errorf("without a hook: %q", got)
	}
	if got := hookEnv(t, "yes | head -c 5000; exit 1").Blocked(t.Context(), "x", nil); len(got) > 2*maxHookReason {
		t.Errorf("the reason is %d bytes", len(got))
	}
}

func TestAHangingHookIsStopped(t *testing.T) {
	env := hookEnv(t, "sleep 30")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if got := env.Blocked(ctx, "x", nil); !strings.Contains(got, "was blocked") {
		t.Errorf("Blocked() = %q", got)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}
