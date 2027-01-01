package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func TestChatSendsThinkOnlyWhenConfigured(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		json.NewEncoder(w).Encode(ChatResponse{Message: llm.Message{Role: "assistant"}})
	}))
	defer srv.Close()

	unset := llm.DefaultOptions()
	if _, err := NewClient(srv.URL, "m", unset).Chat(context.Background(), nil, nil); err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	set := llm.DefaultOptions()
	set.Think = "medium"
	if _, err := NewClient(srv.URL, "m", set).Chat(context.Background(), nil, nil); err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	off := llm.DefaultOptions()
	off.Think = false
	if _, err := NewClient(srv.URL, "m", off).Chat(context.Background(), nil, nil); err != nil {
		t.Fatalf("Chat() error = %v", err)
	}

	if _, ok := bodies[0]["think"]; ok {
		t.Errorf("think sent with no setting: %v", bodies[0]["think"])
	}
	if bodies[1]["think"] != "medium" {
		t.Errorf("think = %v, want the level name", bodies[1]["think"])
	}
	// A false think must reach the server: omitting it would leave thinking on.
	if v, ok := bodies[2]["think"].(bool); !ok || v {
		t.Errorf("think = %v, want false", bodies[2]["think"])
	}
}

func TestChatReportsTruncatedReplies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"length"}`))
	}))
	defer srv.Close()

	got, err := NewClient(srv.URL, "m", llm.DefaultOptions()).Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if !got.Truncated {
		t.Fatal("Truncated = false, want true for done_reason length")
	}
}

func TestChatStreamReportsTruncationFromTheFinalChunk(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"par"},"done":false}` + "\n" +
			`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"length"}` + "\n"))
	}))
	defer srv.Close()

	opts := llm.DefaultOptions()
	opts.Stream = true
	got, err := NewClient(srv.URL, "m", opts).Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if !got.Truncated || got.Content != "par" {
		t.Fatalf("reply = %+v, want truncated with the partial content", got)
	}
}
