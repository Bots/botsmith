package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// DefaultBaseURL is used when BOTSMITH_BASE_URL is unset. It points at
// OpenAI itself; set BOTSMITH_BASE_URL to target OpenRouter or a local
// server instead.
const DefaultBaseURL = "https://api.openai.com/v1"

// Client talks to an OpenAI-compatible chat completions endpoint.
type Client struct {
	BaseURL    string // no trailing slash; "/chat/completions" is appended
	APIKey     string
	HTTPClient *http.Client
}

// NewClientFromEnv builds a Client from BOTSMITH_API_KEY (required) and
// BOTSMITH_BASE_URL (optional, defaults to DefaultBaseURL).
func NewClientFromEnv() (*Client, error) {
	key := os.Getenv("BOTSMITH_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("BOTSMITH_API_KEY is not set")
	}
	return NewClient(key, os.Getenv("BOTSMITH_BASE_URL")), nil
}

// NewClient builds a Client directly from an API key and base URL,
// for callers that don't source either from the environment (e.g.
// the TUI's first-run setup screen, internal/tui's submitSetup). An
// empty baseURL falls back to DefaultBaseURL.
func NewClient(apiKey, baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
}

// Complete performs one non-streaming POST /chat/completions call.
func (c *Client) Complete(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("chat completions request failed: status %d: %s", resp.StatusCode, string(respBody))
	}

	var out ChatResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &out, nil
}
