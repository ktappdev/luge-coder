package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/darkostanimirovic/agentkit"
	"github.com/darkostanimirovic/agentkit/providers"
)

// Provider implements providers.Provider with a configurable base URL.
// This allows using OpenAI-compatible endpoints like OpenRouter, Ollama, etc.
type Provider struct {
	apiKey     string
	baseURL    string
	apiStyle   string // "responses" or "chat"
	httpClient *http.Client
	logger     *slog.Logger
}

// NewProvider creates a new provider with the given base URL.
// The base URL should be the API root (e.g., "https://api.openai.com/v1").
// apiStyle selects the endpoint: "responses" (default) or "chat".
func NewProvider(apiKey, baseURL, apiStyle string, logger *slog.Logger) *Provider {
	if logger == nil {
		logger = slog.Default()
	}
	if apiStyle == "" {
		apiStyle = "responses"
	}
	return &Provider{
		apiKey:     apiKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiStyle:   apiStyle,
		httpClient: &http.Client{Timeout: 120 * time.Second},
		logger:     logger,
	}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "openai-compatible"
}

// Complete generates a non-streaming completion.
func (p *Provider) Complete(ctx context.Context, req providers.CompletionRequest) (*providers.CompletionResponse, error) {
	switch p.apiStyle {
	case "chat":
		return p.chatComplete(ctx, req)
	case "messages":
		return p.messagesComplete(ctx, req)
	default:
		return p.responseComplete(ctx, req)
	}
}

// responseComplete generates a non-streaming completion via Responses API.
func (p *Provider) responseComplete(ctx context.Context, req providers.CompletionRequest) (*providers.CompletionResponse, error) {
	apiReq := p.toAPIRequest(req)

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/responses"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, p.parseAPIError(resp.StatusCode, body)
	}

	var apiResp agentkit.ResponseObject
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return p.fromAPIResponse(&apiResp), nil
}

// Stream generates a streaming completion.
func (p *Provider) Stream(ctx context.Context, req providers.CompletionRequest) (providers.StreamReader, error) {
	switch p.apiStyle {
	case "chat":
		return p.chatStream(ctx, req)
	case "messages":
		return p.messagesStream(ctx, req)
	default:
		return p.responseStream(ctx, req)
	}
}

// responseStream generates a streaming completion via Responses API.
func (p *Provider) responseStream(ctx context.Context, req providers.CompletionRequest) (providers.StreamReader, error) {
	apiReq := p.toAPIRequest(req)
	apiReq.Stream = true

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/responses"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, p.parseAPIError(resp.StatusCode, body)
	}

	return newStreamReader(resp.Body, p.logger), nil
}
