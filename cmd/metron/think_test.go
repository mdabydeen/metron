package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/ollama"
)

func TestRunDoctorWarnsWhenThinkCannotTakeEffect(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cfg := cfgFor("plain-model")
	cfg.Think = "high"
	var out, errOut bytes.Buffer

	runDoctor(context.Background(), &out, &errOut, cfg, "", nil, testEnv(t),
		fakeProber{info: ollama.ModelInfo{Capabilities: []string{"completion", "tools"}}})

	if !strings.Contains(errOut.String(), `think "high" is set, but model plain-model does not advertise thinking`) {
		t.Fatalf("stderr = %q, want a think warning", errOut.String())
	}
}
