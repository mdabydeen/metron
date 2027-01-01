package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Models lists the models the server has.
func (c *Client) Models(ctx context.Context) ([]string, error) {
	show, err := showEndpoint(c.endpoint)
	if err != nil {
		return nil, err
	}
	// No error: showEndpoint has just accepted the URL.
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(show, "show")+"tags", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contact Ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list Ollama models: status %d", resp.StatusCode)
	}
	var body struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode Ollama models: %w", err)
	}
	names := make([]string, len(body.Models))
	for i, m := range body.Models {
		names[i] = m.Name
	}
	return names, nil
}
