package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/internal/config"
	"github.com/mdabydeen/metron/llm"
	"github.com/mdabydeen/metron/tools"
)

func TestOneShotUsesAnOpenAICompatibleServer(t *testing.T) {
	var path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.URL.Path, r.Header.Get("Authorization")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"hello"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "config.json")
	body := fmt.Sprintf(`{"provider":"openai","endpoint":"%s/v1/chat/completions","model":"m","api_key_env":"TEST_KEY"}`, srv.URL)
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("METRON_CONFIG", file)
	t.Setenv("TEST_KEY", "k")
	t.Chdir(t.TempDir())

	var out, errOut strings.Builder
	code := runMain([]string{"-p", "hi"}, strings.NewReader(""), &out, &errOut)

	if code != 0 || !strings.Contains(out.String(), "hello") {
		t.Fatalf("runMain() = %d, out %q, err %q", code, out.String(), errOut.String())
	}
	if path != "/v1/chat/completions" || auth != "Bearer k" {
		t.Fatalf("request to %q with %q, want the endpoint and key used", path, auth)
	}
}

func TestDoctorAcceptsUnknownToolSupport(t *testing.T) {
	cfg := config.Defaults()
	cfg.Provider = config.ProviderOpenAI
	var out, errOut strings.Builder

	runDoctor(t.Context(), &out, &errOut, cfg, "", nil, tools.Env{Root: t.TempDir()},
		fakeProber{info: llm.ModelInfo{ToolSupportUnknown: true}})

	if !strings.Contains(out.String(), "openai: ok") || !strings.Contains(out.String(), "does not say whether it supports tools") {
		t.Fatalf("output = %q, want the limit of the check stated", out.String())
	}
}
