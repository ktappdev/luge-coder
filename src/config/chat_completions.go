package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/darkostanimirovic/agentkit"
	"github.com/darkostanimirovic/agentkit/providers"
)

// ── Chat Completions request/response types ────────────────────────────────

// chatCompletionMessage is a message in the Chat Completions API.
type chatCompletionMessage struct {
	Role       string                   `json:"role"`
	Content    string                   `json:"content,omitempty"`
	ToolCalls  []chatCompletionToolCall `json:"tool_calls,omitempty"`
	ToolCallID string                   `json:"tool_call_id,omitempty"`
}

// chatCompletionToolCall is a tool call in the Chat Completions API.
type chatCompletionToolCall struct {
	ID       string                       `json:"id"`
	Type     string                       `json:"type"`
	Function chatCompletionToolCallFunction `json:"function"`
	Index    int                          `json:"index,omitempty"`
}

// chatCompletionToolCallFunction is the function detail of a tool call.
type chatCompletionToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// chatCompletionRequest is a request to the /v1/chat/completions endpoint.
type chatCompletionRequest struct {
	Model             string                  `json:"model"`
	Messages          []chatCompletionMessage `json:"messages"`
	Tools             []chatCompletionToolDef `json:"tools,omitempty"`
	ToolChoice        string                  `json:"tool_choice,omitempty"`
	Temperature       float32                 `json:"temperature,omitempty"`
	MaxTokens         int                     `json:"max_tokens,omitempty"`
	TopP              float32                 `json:"top_p,omitempty"`
	Stream            bool                    `json:"stream,omitempty"`
	ParallelToolCalls bool                    `json:"parallel_tool_calls,omitempty"`
}

// chatCompletionToolDef is a tool definition for Chat Completions API.
type chatCompletionToolDef struct {
	Type     string                    `json:"type"`
	Function chatCompletionFunctionDef `json:"function"`
}

// chatCompletionFunctionDef is the function schema for a tool.
type chatCompletionFunctionDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	Strict      bool           `json:"strict,omitempty"`
}

// chatCompletionResponse is a non-streaming response from /v1/chat/completions.
type chatCompletionResponse struct {
	ID      string                 `json:"id"`
	Model   string                 `json:"model"`
	Created int64                  `json:"created"`
	Choices []chatCompletionChoice `json:"choices"`
	Usage   agentkit.ResponseUsage `json:"usage"`
}

// chatCompletionChoice is a single choice in a chat completion response.
type chatCompletionChoice struct {
	Index        int                   `json:"index"`
	Message      chatCompletionMessage `json:"message"`
	FinishReason string                `json:"finish_reason"`
}

// chatCompletionStreamChunk is a chunk from a streaming chat completion.
type chatCompletionStreamChunk struct {
	ID      string                       `json:"id"`
	Model   string                       `json:"model"`
	Choices []chatCompletionStreamChoice `json:"choices"`
}

// chatCompletionStreamChoice is a choice in a streaming chunk.
type chatCompletionStreamChoice struct {
	Index        int                   `json:"index"`
	Delta        chatCompletionMessage `json:"delta"`
	FinishReason string                `json:"finish_reason"`
}

// ── Conversion: CompletionRequest → Chat Completions request ────────────────

func (p *Provider) toChatCompletionRequest(req providers.CompletionRequest) chatCompletionRequest {
	apiReq := chatCompletionRequest{
		Model:             req.Model,
		Messages:          p.toChatMessages(req.Messages, req.SystemPrompt),
		Temperature:       req.Temperature,
		MaxTokens:         req.MaxTokens,
		TopP:              req.TopP,
		Stream:            req.Stream,
		ParallelToolCalls: req.ParallelToolCalls,
	}

	if len(req.Tools) > 0 {
		apiReq.Tools = p.toChatTools(req.Tools)
	}

	if req.ToolChoice != "" {
		apiReq.ToolChoice = req.ToolChoice
	}

	return apiReq
}

// toChatMessages converts provider messages to Chat Completions format.
func (p *Provider) toChatMessages(messages []providers.Message, systemPrompt string) []chatCompletionMessage {
	var chatMsgs []chatCompletionMessage

	if systemPrompt != "" {
		chatMsgs = append(chatMsgs, chatCompletionMessage{
			Role:    "system",
			Content: systemPrompt,
		})
	}

	for _, msg := range messages {
		switch msg.Role {
		case providers.RoleTool:
			chatMsgs = append(chatMsgs, chatCompletionMessage{
				Role:       "tool",
				ToolCallID: msg.ToolCallID,
				Content:    msg.Content,
			})

		case providers.RoleAssistant:
			cm := chatCompletionMessage{
				Role:    "assistant",
				Content: msg.Content,
			}
			for _, call := range msg.ToolCalls {
				args := ""
				if call.Arguments != nil {
					if data, err := json.Marshal(call.Arguments); err == nil {
						args = string(data)
					}
				}
				cm.ToolCalls = append(cm.ToolCalls, chatCompletionToolCall{
					ID:   call.ID,
					Type: "function",
					Function: chatCompletionToolCallFunction{
						Name:      call.Name,
						Arguments: args,
					},
				})
			}
			chatMsgs = append(chatMsgs, cm)

		default: // user, system
			chatMsgs = append(chatMsgs, chatCompletionMessage{
				Role:    string(msg.Role),
				Content: msg.Content,
			})
		}
	}

	return chatMsgs
}

// toChatTools converts tools to Chat Completions tool format.
func (p *Provider) toChatTools(tools []providers.ToolDefinition) []chatCompletionToolDef {
	apiTools := make([]chatCompletionToolDef, len(tools))
	for i, t := range tools {
		apiTools[i] = chatCompletionToolDef{
			Type: "function",
			Function: chatCompletionFunctionDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
				Strict:      true,
			},
		}
	}
	return apiTools
}

// ── Conversion: Chat Completions response → CompletionResponse ──────────────

func (p *Provider) fromChatCompletionResponse(resp *chatCompletionResponse) *providers.CompletionResponse {
	if len(resp.Choices) == 0 {
		return &providers.CompletionResponse{ID: resp.ID, Model: resp.Model}
	}

	choice := resp.Choices[0]
	domainResp := &providers.CompletionResponse{
		ID:    resp.ID,
		Model: resp.Model,
	}

	msg := choice.Message
	domainResp.Content = msg.Content

	for _, tc := range msg.ToolCalls {
		var args map[string]any
		json.Unmarshal([]byte(tc.Function.Arguments), &args)
		domainResp.ToolCalls = append(domainResp.ToolCalls, providers.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}

	domainResp.Usage = providers.TokenUsage{
		PromptTokens:     resp.Usage.InputTokens,
		CompletionTokens: resp.Usage.OutputTokens,
		ReasoningTokens:  resp.Usage.ReasoningTokens,
		TotalTokens:      resp.Usage.TotalTokens,
	}

	switch choice.FinishReason {
	case "tool_calls":
		domainResp.FinishReason = providers.FinishReasonToolCalls
	case "stop":
		domainResp.FinishReason = providers.FinishReasonStop
	case "length":
		domainResp.FinishReason = providers.FinishReasonLength
	default:
		domainResp.FinishReason = providers.FinishReasonStop
	}

	return domainResp
}

// ── Provider dispatch methods ───────────────────────────────────────────────

// chatComplete generates a non-streaming completion via Chat Completions API.
func (p *Provider) chatComplete(ctx context.Context, req providers.CompletionRequest) (*providers.CompletionResponse, error) {
	apiReq := p.toChatCompletionRequest(req)

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/chat/completions"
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

	var apiResp chatCompletionResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return p.fromChatCompletionResponse(&apiResp), nil
}

// chatStream generates a streaming completion via Chat Completions API.
func (p *Provider) chatStream(ctx context.Context, req providers.CompletionRequest) (providers.StreamReader, error) {
	apiReq := p.toChatCompletionRequest(req)
	apiReq.Stream = true

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/chat/completions"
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

	return newChatStreamReader(resp.Body, p.logger), nil
}
