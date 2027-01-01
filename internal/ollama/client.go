package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type ToolCall struct {
	Function struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"function"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// ToolName identifies which tool a role:"tool" message answers. Without it
	// a reply carrying several tool calls comes back as N anonymous results in
	// arrival order, leaving the model to guess the pairing -- exactly the
	// guessing the system prompt forbids.
	ToolName  string     `json:"tool_name,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}

type Tool struct {
	Type     string `json:"type"`
	Function any    `json:"function"`
}

type ChatRequest struct {
	Model    string         `json:"model"`
	Messages []Message      `json:"messages"`
	Tools    []Tool         `json:"tools,omitempty"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
	// Think is omitted unless the operator set it. Reasoning models think by
	// default, and the right setting differs per model: a bool for models that
	// can switch thinking off, a level name for those that grade it.
	Think any `json:"think,omitempty"`
}

type ChatResponse struct {
	Message Message `json:"message"`
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`
	// Ollama reports what the exchange actually cost. metron's whole premise is
	// bounding that number, so it is measured rather than discarded.
	PromptEvalCount int `json:"prompt_eval_count"`
	EvalCount       int `json:"eval_count"`
	// DoneReason is "stop" for a finished reply and "length" when the model ran
	// into num_predict. A reasoning model that spends its whole budget thinking
	// returns "length" with no content, which must not be mistaken for an answer.
	DoneReason string `json:"done_reason"`
}

// Usage is the token cost of one model call.
type Usage struct {
	PromptTokens int // tokens the request occupied, history included
	GenTokens    int // tokens the model produced
}

// Add accumulates the cost of another call.
func (u *Usage) Add(other Usage) {
	u.PromptTokens += other.PromptTokens
	u.GenTokens += other.GenTokens
}

// Reply pairs the model's message with what it cost to obtain.
type Reply struct {
	Message
	Usage Usage
	// Truncated reports that generation stopped at the output budget rather
	// than at the end of the reply.
	Truncated bool
}

// Options carries the per-request generation settings, the idle timeout and
// where streamed content is echoed.
type Options struct {
	Temperature     float64
	TopP            float64
	NumCtx          int
	MaxOutputTokens int

	// Timeout bounds silence, not total generation. A total deadline is the
	// wrong shape for a local model: a big one legitimately spends minutes on a
	// reply, and cutting it off mid-thought is the failure this avoids.
	Timeout time.Duration

	// Stream requests incremental output. When false the client waits for the
	// whole reply, which is what a scripted caller wants.
	Stream bool

	// Sink receives content as it arrives while streaming. nil discards it --
	// the assembled reply is returned either way.
	Sink io.Writer

	// Think is sent as the request's think field when non-nil: false or true
	// for models that switch reasoning on and off, or a level such as "low" for
	// models that grade it. nil leaves the choice to the model.
	Think any
}

// DefaultOptions matches metron's built-in configuration.
func DefaultOptions() Options {
	return Options{Temperature: 0.1, TopP: 0.95, NumCtx: 16384, MaxOutputTokens: 4096, Timeout: 180 * time.Second}
}

type Client struct {
	endpoint string
	model    string
	opts     Options
	http     *http.Client
}

// ModelInfo is the small part of Ollama's model metadata that metron needs to
// decide whether a configured model can drive tools.
type ModelInfo struct {
	Capabilities []string `json:"capabilities"`
}

// Probe verifies that the configured Ollama endpoint is reachable, the model
// exists, and the server can return its capabilities without running an
// inference. It powers the CLI's fast, side-effect-free --doctor check.
func (c *Client) Probe(ctx context.Context) (ModelInfo, error) {
	endpoint, err := showEndpoint(c.endpoint)
	if err != nil {
		return ModelInfo{}, err
	}
	var payload bytes.Buffer
	_ = json.NewEncoder(&payload).Encode(map[string]string{"model": c.model})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &payload)
	if err != nil {
		return ModelInfo{}, fmt.Errorf("create model probe: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return ModelInfo{}, fmt.Errorf("contact Ollama: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return ModelInfo{}, fmt.Errorf("ollama model check failed (status %d): %s",
			resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var info ModelInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return ModelInfo{}, fmt.Errorf("decode Ollama model details: %w", err)
	}
	return info, nil
}

// Supports reports whether Ollama advertised a named model capability.
func (m ModelInfo) Supports(capability string) bool {
	return slices.Contains(m.Capabilities, capability)
}

func showEndpoint(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid Ollama endpoint: %w", err)
	}
	// Probe rewrites the chat path to /api/show, so unlike Chat it requires the
	// suffix the operator can otherwise get wrong.
	if !strings.HasSuffix(u.Path, "/api/chat") {
		return "", fmt.Errorf("invalid Ollama chat endpoint %q (want http(s)://host/api/chat)", endpoint)
	}
	if err := endpointAllowed(u, endpoint); err != nil {
		return "", err
	}
	u.Path = strings.TrimSuffix(u.Path, "/api/chat") + "/api/show"
	u.RawPath = ""
	return u.String(), nil
}

func NewClient(endpoint, model string, opts Options) *Client {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultOptions().Timeout
	}
	cl := &Client{
		endpoint: endpoint,
		model:    model,
		opts:     opts,
		// No client-level timeout: it would cap the whole exchange. The idle
		// watchdog in Chat cancels a stalled request instead.
		http: &http.Client{},
	}
	// A redirect is a hop to a host the operator did not point metron at, so
	// the client revalidates every hop the way it validates the configured
	// endpoint, keeping the exfiltration surface closed across redirects too.
	cl.http.CheckRedirect = checkRedirect
	return cl
}

// checkRedirect is the guard the client installs on every request. Ollama
// does not redirect, so any hop is a sign of a misconfigured or hostile
// endpoint: the guard refuses a hop that leaves the host the operator
// configured and re-validates the hop's scheme, so a redirect can neither
// exfiltrate the request to a different host nor smuggle it onto a scheme
// the endpoint guard already refuses. via[0] is the request metron sent from
// the configured endpoint, so its host is the one the operator chose; http
// never calls CheckRedirect with an empty via.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if req == nil || req.URL == nil || len(via) == 0 || via[0] == nil || via[0].URL == nil {
		return errRedirect
	}
	if via[0].URL.Host != req.URL.Host || via[0].URL.Scheme != req.URL.Scheme {
		return errRedirect
	}
	if err := endpointAllowed(req.URL, req.URL.String()); err != nil {
		return errRedirect
	}
	return nil
}

// errRedirect is returned by checkRedirect. The caller wraps it into the
// same "ollama http post" error as a transport failure, so the model reads
// a refusal rather than acting on a reply that reached it the long way.
var errRedirect = errors.New(
	"redirect refused: it changes the configured host or scheme, or uses a non-http(s) scheme")

func (c *Client) Chat(ctx context.Context, messages []Message, tools []Tool) (*Reply, error) {
	if err := validateEndpoint(c.endpoint); err != nil {
		return nil, err
	}

	reqBody := ChatRequest{
		Model:    c.model,
		Messages: messages,
		Tools:    tools,
		Stream:   c.opts.Stream,
		Options: map[string]any{
			"temperature": c.opts.Temperature,
			"top_p":       c.opts.TopP,
			"num_ctx":     c.opts.NumCtx,
			"num_predict": c.opts.MaxOutputTokens,
		},
		Think: c.opts.Think,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// The watchdog fires only if nothing has arrived for the whole timeout, so
	// a long-but-progressing generation is never cut off.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watchdog := time.AfterFunc(c.opts.Timeout, cancel)
	defer watchdog.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama http post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(b))
	}

	if c.opts.Stream {
		return c.readStream(resp.Body, watchdog)
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return replyFrom(chatResp, chatResp.Message), nil
}

// readStream assembles Ollama's NDJSON chunks into one reply, echoing content
// to the sink as it arrives and resetting the idle watchdog on every chunk.
func (c *Client) readStream(body io.Reader, watchdog *time.Timer) (*Reply, error) {
	var (
		assembled ollamaStream
		dec       = json.NewDecoder(body)
	)
	for {
		var chunk ChatResponse
		if err := dec.Decode(&chunk); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("decode stream: %w", err)
		}
		// A failure after HTTP 200 arrives in-band. Don't dispatch any tool
		// calls accumulated before it as if the reply had completed.
		if chunk.Error != "" {
			return nil, fmt.Errorf("ollama stream error: %s", chunk.Error)
		}
		watchdog.Reset(c.opts.Timeout)

		if chunk.Message.Content != "" {
			assembled.content.WriteString(chunk.Message.Content)
			if c.opts.Sink != nil {
				fmt.Fprint(c.opts.Sink, chunk.Message.Content)
			}
		}
		assembled.toolCalls = append(assembled.toolCalls, chunk.Message.ToolCalls...)
		if chunk.Message.Role != "" {
			assembled.role = chunk.Message.Role
		}
		if chunk.Done {
			assembled.final = chunk
			break
		}
	}

	return replyFrom(assembled.final, Message{
		Role:      assembled.role,
		Content:   assembled.content.String(),
		ToolCalls: assembled.toolCalls,
	}), nil
}

// ollamaStream is the partial reply being assembled from chunks.
type ollamaStream struct {
	role      string
	content   strings.Builder
	toolCalls []ToolCall
	final     ChatResponse
}

func replyFrom(resp ChatResponse, msg Message) *Reply {
	return &Reply{
		Message: msg,
		Usage: Usage{
			PromptTokens: resp.PromptEvalCount,
			GenTokens:    resp.EvalCount,
		},
		Truncated: resp.DoneReason == "length",
	}
}
