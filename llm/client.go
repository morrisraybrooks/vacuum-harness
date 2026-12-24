// Package llm is the vacuum-harness LLM client. It talks to any
// OpenAI-compatible chat-completions endpoint. The default target is
// Mistral (https://api.mistral.ai/v1), with safe_prompt disabled so the
// model answers without Mistral's safety-prompt prefix.
//
// The client is deliberately stdlib-only: no new module dependencies.
// The API key is never stored in config or logged; it is read from an
// environment variable (default MISTRAL_API_KEY) at request time.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Role constants for chat messages.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message is one turn in a chat conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Config describes an OpenAI-compatible endpoint.
type Config struct {
	// BaseURL is the API root, e.g. https://api.mistral.ai/v1
	BaseURL string
	// Model is the model name sent in the request body.
	Model string
	// APIKey is the literal API key (optional). If empty, falls back to
	// reading from APIKeyEnv. The key itself is never logged.
	APIKey string
	// APIKeyEnv names the environment variable holding the key. The key
	// itself is never kept in this struct, so it cannot be logged.
	APIKeyEnv string
	// Temperature and MaxTokens are request defaults; a per-call Request
	// may override them.
	Temperature float64
	MaxTokens   int
	// SafePrompt controls Mistral's safety-prompt prefix. false = spicy.
	SafePrompt bool
	// Timeout bounds a single request.
	Timeout time.Duration
}

// DefaultMistralConfig returns the spicy Mistral configuration.
func DefaultMistralConfig() Config {
	return Config{
		BaseURL:     "https://api.mistral.ai/v1",
		Model:       "mistral-small-latest",
		APIKeyEnv:   "MISTRAL_API_KEY",
		Temperature: 0.9,
		MaxTokens:   1024,
		SafePrompt:  false,
		Timeout:     120 * time.Second,
	}
}

// Client sends chat completions to one configured endpoint.
type Client struct {
	cfg  Config
	http *http.Client
}

// New builds a client. It returns an error only if the configuration is
// unusable; it does not touch the network and does not require the key to
// be present yet (the key is read per request).
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("llm: BaseURL is required")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, fmt.Errorf("llm: Model is required")
	}
	if cfg.APIKeyEnv == "" {
		cfg.APIKeyEnv = "MISTRAL_API_KEY"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 120 * time.Second
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}, nil
}

// Model reports the configured model name.
func (c *Client) Model() string { return c.cfg.Model }

// Request is a single chat call. Zero-value Temperature/MaxTokens fall back
// to the client's configured defaults.
type Request struct {
	Messages    []Message
	Temperature *float64
	MaxTokens   int
}

// Complete sends messages and returns the assistant's reply text.
func (c *Client) Complete(ctx context.Context, req Request) (string, error) {
	key := strings.TrimSpace(c.cfg.APIKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv(c.cfg.APIKeyEnv))
	}
	if key == "" {
		return "", fmt.Errorf("llm: API key is empty (set via config or %s env var)", c.cfg.APIKeyEnv)
	}

	temp := c.cfg.Temperature
	if req.Temperature != nil {
		temp = *req.Temperature
	}
	maxTok := c.cfg.MaxTokens
	if req.MaxTokens > 0 {
		maxTok = req.MaxTokens
	}

	payload := map[string]interface{}{
		"model":       c.cfg.Model,
		"messages":    req.Messages,
		"temperature": temp,
		"max_tokens":  maxTok,
		"safe_prompt": c.cfg.SafePrompt,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("llm: marshal request: %w", err)
	}

	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+key)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("llm: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm: endpoint returned %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("llm: decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("llm: endpoint returned no choices")
	}
	return extractText(parsed.Choices[0].Message.Content)
}

// extractText reads the assistant content, which OpenAI-compatible servers
// return as a plain string, but which Mistral's reasoning models return as an
// array of typed chunks. Only the visible "text" chunks are kept; hidden
// "thinking" chunks are discarded.
func extractText(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", fmt.Errorf("llm: decode string content: %w", err)
		}
		return s, nil
	}
	var chunks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &chunks); err != nil {
		return "", fmt.Errorf("llm: decode chunk content: %w", err)
	}
	var b strings.Builder
	for _, ch := range chunks {
		if ch.Type == "text" && ch.Text != "" {
			b.WriteString(ch.Text)
		}
	}
	return b.String(), nil
}
