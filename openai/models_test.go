package openai

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func TestModelDiscoveryPreservesPrefixQueryAndAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy/v1/models" || r.URL.Query().Get("tenant") != "local" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		fmt.Fprint(w, `{"data":[{"id":""},{"id":"coder"}]}`)
	}))
	defer server.Close()
	c := NewClient(server.URL+"/proxy/v1/chat/completions?tenant=local", "coder", llm.Options{APIKey: "secret"})
	info, err := c.Probe(context.Background())
	if err != nil || !info.ToolSupportUnknown || info.Supports("tools") {
		t.Fatal(info, err)
	}
	c.model = "missing"
	if _, err := c.Probe(context.Background()); err == nil {
		t.Fatal("missing model passed")
	}
}

func TestModelDiscoveryFailuresAndBounds(t *testing.T) {
	for _, body := range []string{"bad JSON", strings.Repeat(" ", 1<<20) + `{"data":[]}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		_, err := NewClient(server.URL+"/chat/completions", "m", llm.Options{}).Models(context.Background())
		server.Close()
		if err == nil {
			t.Fatal("invalid/oversized response passed")
		}
	}
	for _, endpoint := range []string{"%", "file:///chat/completions", "http://localhost/wrong"} {
		if _, err := NewClient(endpoint, "m", llm.Options{}).Models(context.Background()); err == nil {
			t.Fatal(endpoint)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer server.Close()
	if _, err := NewClient(server.URL+"/chat/completions", "m", llm.Options{}).Models(context.Background()); err == nil {
		t.Fatal("HTTP failure passed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewClient(server.URL+"/chat/completions", "m", llm.Options{}).Models(ctx); err == nil {
		t.Fatal("cancellation passed")
	}
}

func TestProviderRedactsCredentialErrorsAndRejectsInvalidRequest(t *testing.T) {
	for _, stream := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if stream {
				fmt.Fprint(w, "data: {\"error\":{\"message\":\"secret-value\"}}\n\n")
			} else {
				w.WriteHeader(401)
				fmt.Fprint(w, "secret-value")
			}
		}))
		c := NewClient(server.URL, "m", llm.Options{APIKey: "secret-value", Stream: stream})
		_, err := c.Chat(context.Background(), nil, nil)
		server.Close()
		if err == nil || strings.Contains(err.Error(), "secret-value") || !strings.Contains(err.Error(), "REDACTED") {
			t.Fatal(err)
		}
	}
	c := NewClient("http://localhost", "m", llm.Options{Temperature: math.NaN()})
	if _, err := c.Chat(context.Background(), nil, nil); err == nil || !strings.Contains(err.Error(), "encode request") {
		t.Fatal(err)
	}
}

func TestRepeatedToolCallsKeepDistinctServerIDs(t *testing.T) {
	calls := []wireToolCall{{ID: "first"}, {ID: "second"}}
	for i := range calls {
		calls[i].Function.Name = "view_slice"
		calls[i].Function.Arguments = `{"path":"a.go"}`
	}
	parsed, err := fromWireCalls(calls)
	if err != nil || parsed[0].ID != "first" || parsed[1].ID != "second" {
		t.Fatal(parsed, err)
	}
	messages := []llm.Message{{Role: "assistant", ToolCalls: parsed}, {Role: "tool", ToolName: "view_slice", ToolCallID: "first", Content: "a"}, {Role: "tool", ToolName: "view_slice", ToolCallID: "second", Content: "b"}}
	wire := toWire(messages)
	if wire[0].ToolCalls[0].ID != wire[1].ToolCallID || wire[0].ToolCalls[1].ID != wire[2].ToolCallID || wire[1].ToolCallID == wire[2].ToolCallID {
		t.Fatal(wire)
	}
}

func TestProviderMetadataAndToolArgumentsRejectInvalidInputs(t *testing.T) {
	c := NewClient("http://localhost/v1/chat/completions", "model", llm.Options{})
	// Invalid API input should fail before any network request.
	_, err := c.Models(nil) //nolint:staticcheck // Deliberately invalid API input.
	if err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := NewClient("invalid", "model", llm.Options{}).Probe(t.Context()); err == nil {
		t.Fatal("metadata failure hidden")
	}
	var call llm.ToolCall
	call.Function.Name = "view_slice"
	call.Function.Arguments = map[string]any{"path": math.NaN()}
	if _, err := c.Chat(t.Context(), []llm.Message{{Role: "assistant", ToolCalls: []llm.ToolCall{call}}}, nil); err == nil || !strings.Contains(err.Error(), "encode tool arguments") {
		t.Fatal(err)
	}
}

func TestCredentialRedactionPreservesCancellationIdentity(t *testing.T) {
	c := NewClient("http://localhost/v1/chat/completions", "model", llm.Options{APIKey: "private-value"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Models(ctx)
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "private-value") {
		t.Fatal("cancellation identity lost", err)
	}
}
