// Package llm is a minimal OpenAI-compatible chat completions client
// (vLLM, Ollama, OpenAI, or any gateway that speaks /v1/chat/completions).
package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/chasehammett/ragkit/internal/httpx"
)

// Completer generates text from a system and user prompt.
type Completer interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// Client calls /chat/completions.
type Client struct {
	BaseURL     string
	Model       string
	APIKey      string
	Temperature float64
	MaxTokens   int
	MaxRetries  int
	Backoff     time.Duration
	HTTP        *http.Client
}

// Complete implements Completer.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	msgs := []map[string]string{}
	if system != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": system})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": user})
	req := map[string]any{"model": c.Model, "messages": msgs, "temperature": c.Temperature}
	if c.MaxTokens > 0 {
		req["max_tokens"] = c.MaxTokens
	}
	body, _ := json.Marshal(req)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 300 * time.Second}
	}
	retries := c.MaxRetries
	if retries == 0 {
		retries = 3
	}
	backoff := c.Backoff
	if backoff == 0 {
		backoff = time.Second
	}
	resp, err := httpx.PostJSON(ctx, hc, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", c.APIKey, body, max(retries, 0), backoff)
	if err != nil {
		return "", fmt.Errorf("llm: %w", err)
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(resp, &r); err != nil {
		return "", fmt.Errorf("llm: decode response: %w", err)
	}
	if len(r.Choices) == 0 {
		return "", fmt.Errorf("llm: response has no choices")
	}
	return strings.TrimSpace(r.Choices[0].Message.Content), nil
}
