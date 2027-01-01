package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

// stream runs one streamed chat against a server that sends body.
func stream(t *testing.T, body string) (*llm.Reply, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	opts := llm.DefaultOptions()
	opts.Stream = true
	return NewClient(srv.URL, "m", opts).Chat(context.Background(), nil, nil)
}

func TestChatRefusesRedirects(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()

	_, err := NewClient(srv.URL, "m", llm.DefaultOptions()).Chat(context.Background(), nil, nil)

	if err == nil || !strings.Contains(err.Error(), "redirect refused") || reached {
		t.Fatalf("Chat() error = %v, second host reached = %v", err, reached)
	}
}

func TestChatRefusesEndpointsThatAreNotHTTP(t *testing.T) {
	for _, endpoint := range []string{"file:///etc/passwd", "ftp://host/x", "http:///v1/chat/completions"} {
		_, err := NewClient(endpoint, "m", llm.DefaultOptions()).Chat(context.Background(), nil, nil)
		if err == nil || !strings.Contains(err.Error(), "invalid endpoint") {
			t.Errorf("Chat(%q) error = %v, want it refused", endpoint, err)
		}
	}
}

func TestStreamCutOffMidReplyIsAnError(t *testing.T) {
	_, err := stream(t, `data: {"choices":[{"delta":{"content":"half an ans"}}]}`+"\n\n")
	if err == nil || !strings.Contains(err.Error(), "before the reply was finished") {
		t.Fatalf("Chat() error = %v, want the dropped stream reported", err)
	}
}

func TestReachingTheTokenLimitIsReported(t *testing.T) {
	reply, err := stream(t, `data: {"choices":[{"delta":{"content":"cut"},"finish_reason":"length"}]}`+"\n\n")
	if err != nil || !reply.Truncated {
		t.Fatalf("Chat() = %+v, %v, want a truncated reply", reply, err)
	}
	c, _, _ := serve(t, 200, `{"choices":[{"message":{"content":"all"},"finish_reason":"stop"}]}`)
	reply, err = c.Chat(context.Background(), nil, nil)
	if err != nil || reply.Truncated {
		t.Fatalf("Chat() = %+v, %v, want a finished reply", reply, err)
	}
}

func TestMissingRoleAndCallIDsAreFilledIn(t *testing.T) {
	c, _, _ := serve(t, 200, `{"choices":[{"message":{"tool_calls":[
		{"function":{"name":"a","arguments":"{}"}},{"function":{"name":"a","arguments":"{}"}}]}}]}`)

	reply, err := c.Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if reply.Role != "assistant" {
		t.Errorf("role = %q, want assistant", reply.Role)
	}
	if first, second := reply.ToolCalls[0].ID, reply.ToolCalls[1].ID; first == "" || first == second {
		t.Errorf("call IDs = %q and %q, want two distinct ones", first, second)
	}
}
