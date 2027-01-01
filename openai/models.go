package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/mdabydeen/metron/llm"
)

// Models lists the model names the endpoint offers, at most 200.
func (c *Client) Models(ctx context.Context) (names []string, err error) {
	defer func() {
		if err != nil {
			err = c.redactError(err)
		}
	}()
	u, err := url.Parse(c.endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint: %w", err)
	}
	if err := checkURL(u); err != nil {
		return nil, err
	}
	if !strings.HasSuffix(u.Path, "/chat/completions") {
		return nil, fmt.Errorf("invalid endpoint %q (want a path ending in /chat/completions)", c.endpoint)
	}
	u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + "/models"
	u.RawPath = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	if c.opts.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.opts.APIKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model listing returned HTTP %d", resp.StatusCode)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	for _, model := range body.Data {
		if model.ID != "" && len(names) < 200 {
			names = append(names, model.ID)
		}
	}
	return names, nil
}

// Probe checks that the endpoint answers and offers the configured model. This
// API does not say whether a model can call tools, so that is reported as unknown.
func (c *Client) Probe(ctx context.Context) (llm.ModelInfo, error) {
	names, err := c.Models(ctx)
	if err != nil {
		return llm.ModelInfo{}, err
	}
	for _, name := range names {
		if name == c.model {
			return llm.ModelInfo{ToolSupportUnknown: true}, nil
		}
	}
	return llm.ModelInfo{}, fmt.Errorf("model %q is not available from the configured endpoint", c.model)
}

// redactedError hides the API key in an error message. Error text may echo credentials supplied to a proxy. Preserve errors.Is while
// redacting the key from every returned diagnostic, including streamed failures.
type redactedError struct {
	err  error
	text string
}

func (e redactedError) Error() string { return e.text }
func (e redactedError) Unwrap() error { return e.err }
func (c *Client) redactError(err error) error {
	if c.opts.APIKey == "" {
		return err
	}
	return redactedError{err: err, text: strings.ReplaceAll(err.Error(), c.opts.APIKey, "[REDACTED]")}
}
