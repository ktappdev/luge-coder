package config

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/darkostanimirovic/agentkit/providers"
)

// ── Anthropic Messages API types ────────────────────────────────────────────

// messagesRequest is a request to the Anthropic /messages endpoint.
type messagesRequest struct {
	Model       string            `json:"model"`
	MaxTokens   int               `json:"max_tokens"`
	Messages    []messagesMessage `json:"messages"`
	System      string            `json:"system,omitempty"`
	Tools       []messagesTool    `json:"tools,omitempty"`
	ToolChoice  string            `json:"tool_choice,omitempty"`
	Stream      bool              `json:"stream,omitempty"`
	Temperature float32           `json:"temperature,omitempty"`
	TopP        float32           `json:"top_p,omitempty"`
}

// messagesMessage is a message in the Anthropic Messages API.
type messagesMessage struct {
	Role      string `json:"role"`
	Content   any    `json:"content"`
	ToolUseID string `json:"tool_use_id,omitempty"`
}

// messagesContentBlock is a content block in an Anthropic message.
type messagesContentBlock struct {
	Type      string `json:"type"`
	Text      string `json:"text,omitempty"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Input     any    `json:"input,omitempty"`
	ToolUseID string `json:"tool_use_id,omitempty"`
	Content   any    `json:"content,omitempty"`
}

// messagesTool is a tool definition for Anthropic Messages API.
type messagesTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"input_schema"`
}

// messagesResponse is a non-streaming response from /messages.
type messagesResponse struct {
	ID           string                 `json:"id"`
	Type         string                 `json:"type"`
	Role         string                 `json:"role"`
	Content      []messagesContentBlock `json:"content"`
	Model        string                 `json:"model"`
	StopReason   string                 `json:"stop_reason"`
	StopSequence *string                `json:"stop_sequence"`
	Usage        messagesUsage          `json:"usage"`
	Error        *messagesError         `json:"error,omitempty"`
}

// messagesUsage is token usage from Anthropic API.
type messagesUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// messagesError is an error from the Anthropic API.
type messagesError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// messagesStreamEvent is a parsed SSE event from the streaming /messages endpoint.
type messagesStreamEvent struct {
	Type         string                `json:"type"`
	Index        int                   `json:"index,omitempty"`
	ContentBlock *messagesContentBlock `json:"content_block,omitempty"`
	Delta        *messagesDelta        `json:"delta,omitempty"`
	Message      *messagesResponse     `json:"message,omitempty"`
	Usage        *messagesUsage        `json:"usage,omitempty"`
}

// messagesDelta is a delta in a streaming content block.
type messagesDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	PartialJSON string `json:"partial_json,omitempty"`
	StopReason  string `json:"stop_reason,omitempty"`
}

// ── Conversion: CompletionRequest → Messages API request ────────────────────

func (p *Provider) toMessagesRequest(req providers.CompletionRequest) messagesRequest {
	apiReq := messagesRequest{
		Model:       req.Model,
		MaxTokens:   req.MaxTokens,
		System:      req.SystemPrompt,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      req.Stream,
	}

	if apiReq.MaxTokens == 0 {
		apiReq.MaxTokens = 4096
	}

	apiReq.Messages = p.toMessagesMessages(req.Messages)

	if len(req.Tools) > 0 {
		apiReq.Tools = p.toMessagesTools(req.Tools)
	}

	// Anthropic defaults to "auto" — only pass explicit non-auto values
	if req.ToolChoice != "" && req.ToolChoice != "auto" {
		apiReq.ToolChoice = req.ToolChoice
	}

	return apiReq
}

// toMessagesMessages converts provider messages to Anthropic Messages format.
func (p *Provider) toMessagesMessages(messages []providers.Message) []messagesMessage {
	var msgMsgs []messagesMessage

	for _, msg := range messages {
		switch msg.Role {
		case providers.RoleTool:
			msgMsgs = append(msgMsgs, messagesMessage{
				Role: "user",
				Content: []messagesContentBlock{
					{
						Type:      "tool_result",
						ToolUseID: msg.ToolCallID,
						Content:   msg.Content,
					},
				},
			})

		case providers.RoleAssistant:
			var blocks []messagesContentBlock

			if msg.Content != "" {
				blocks = append(blocks, messagesContentBlock{
					Type: "text",
					Text: msg.Content,
				})
			}

			for _, call := range msg.ToolCalls {
				var input map[string]any
				if call.Arguments != nil {
					input = call.Arguments
				} else {
					input = map[string]any{}
				}
				blocks = append(blocks, messagesContentBlock{
					Type:  "tool_use",
					ID:    call.ID,
					Name:  call.Name,
					Input: input,
				})
			}

			if len(blocks) == 0 {
				blocks = append(blocks, messagesContentBlock{Type: "text", Text: ""})
			}

			msgMsgs = append(msgMsgs, messagesMessage{
				Role:    "assistant",
				Content: blocks,
			})

		default: // user, system
			msgMsgs = append(msgMsgs, messagesMessage{
				Role:    string(msg.Role),
				Content: msg.Content,
			})
		}
	}

	return msgMsgs
}

// toMessagesTools converts tools to Anthropic tool format.
func (p *Provider) toMessagesTools(tools []providers.ToolDefinition) []messagesTool {
	apiTools := make([]messagesTool, len(tools))
	for i, t := range tools {
		apiTools[i] = messagesTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.Parameters,
		}
	}
	return apiTools
}

// ── Conversion: Messages API response → CompletionResponse ──────────────────

func (p *Provider) fromMessagesResponse(resp *messagesResponse) *providers.CompletionResponse {
	domainResp := &providers.CompletionResponse{
		ID:    resp.ID,
		Model: resp.Model,
	}

	for _, block := range resp.Content {
		switch block.Type {
		case "text":
			domainResp.Content += block.Text
		case "tool_use":
			var args map[string]any
			if block.Input != nil {
				if m, ok := block.Input.(map[string]any); ok {
					args = m
				}
			}
			domainResp.ToolCalls = append(domainResp.ToolCalls, providers.ToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: args,
			})
		}
	}

	domainResp.Usage = providers.TokenUsage{
		PromptTokens:     resp.Usage.InputTokens,
		CompletionTokens: resp.Usage.OutputTokens,
		TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
	}

	switch resp.StopReason {
	case "tool_use":
		domainResp.FinishReason = providers.FinishReasonToolCalls
	case "end_turn", "stop_sequence":
		domainResp.FinishReason = providers.FinishReasonStop
	case "max_tokens":
		domainResp.FinishReason = providers.FinishReasonLength
	default:
		domainResp.FinishReason = providers.FinishReasonStop
	}

	return domainResp
}

// ── Provider dispatch methods ───────────────────────────────────────────────

// messagesComplete generates a non-streaming completion via Anthropic Messages API.
func (p *Provider) messagesComplete(ctx context.Context, req providers.CompletionRequest) (*providers.CompletionResponse, error) {
	apiReq := p.toMessagesRequest(req)

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/messages"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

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

	var apiResp messagesResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return p.fromMessagesResponse(&apiResp), nil
}

// messagesStream generates a streaming completion via Anthropic Messages API.
func (p *Provider) messagesStream(ctx context.Context, req providers.CompletionRequest) (providers.StreamReader, error) {
	apiReq := p.toMessagesRequest(req)
	apiReq.Stream = true

	jsonData, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := p.baseURL + "/messages"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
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

	return newMessagesStreamReader(resp.Body, p.logger), nil
}

// ── Messages API stream reader ──────────────────────────────────────────────

// messagesStreamReader parses SSE chunks from the Anthropic Messages streaming endpoint.
type messagesStreamReader struct {
	reader  io.ReadCloser
	scanner *bufio.Scanner
	logger  *slog.Logger
	closed  bool

	// Accumulators for tool calls
	curToolID   string
	curToolName string
	curToolArgs string
}

func newMessagesStreamReader(reader io.ReadCloser, logger *slog.Logger) *messagesStreamReader {
	if logger == nil {
		logger = slog.Default()
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	return &messagesStreamReader{
		reader:  reader,
		scanner: scanner,
		logger:  logger,
	}
}

func (s *messagesStreamReader) Next() (*providers.StreamChunk, error) {
	if s.closed {
		return nil, io.EOF
	}

	for s.scanner.Scan() {
		line := s.scanner.Text()

		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			return nil, io.EOF
		}

		var event messagesStreamEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return nil, fmt.Errorf("failed to parse SSE event: %w (data: %s)", err, data)
		}

		return s.parseEvent(&event)
	}

	if err := s.scanner.Err(); err != nil {
		return nil, err
	}

	return nil, io.EOF
}

func (s *messagesStreamReader) parseEvent(event *messagesStreamEvent) (*providers.StreamChunk, error) {
	sc := &providers.StreamChunk{}

	switch event.Type {
	case "message_start":
		if event.Message != nil {
			sc.Usage = &providers.TokenUsage{
				PromptTokens:     event.Message.Usage.InputTokens,
				CompletionTokens: event.Message.Usage.OutputTokens,
				TotalTokens:      event.Message.Usage.InputTokens + event.Message.Usage.OutputTokens,
			}
		}

	case "content_block_start":
		if event.ContentBlock != nil && event.ContentBlock.Type == "tool_use" {
			s.flushToolCall(sc)
			s.curToolID = event.ContentBlock.ID
			s.curToolName = event.ContentBlock.Name
			s.curToolArgs = ""
		}

	case "content_block_delta":
		if event.Delta != nil {
			switch event.Delta.Type {
			case "text_delta":
				sc.Content = event.Delta.Text
			case "input_json_delta":
				s.curToolArgs += event.Delta.PartialJSON
				sc.ToolArgs = event.Delta.PartialJSON
				sc.ToolCallID = s.curToolID
				sc.ToolName = s.curToolName
			}
		}

	case "content_block_stop":
		s.flushToolCall(sc)

	case "message_delta":
		if event.Delta != nil && event.Delta.StopReason != "" {
			s.flushToolCall(sc)
			sc.IsComplete = true
			switch event.Delta.StopReason {
			case "tool_use":
				sc.FinishReason = providers.FinishReasonToolCalls
			case "end_turn", "stop_sequence":
				sc.FinishReason = providers.FinishReasonStop
			case "max_tokens":
				sc.FinishReason = providers.FinishReasonLength
			default:
				sc.FinishReason = providers.FinishReasonStop
			}
		}
		if event.Usage != nil {
			sc.Usage = &providers.TokenUsage{
				PromptTokens:     event.Usage.InputTokens,
				CompletionTokens: event.Usage.OutputTokens,
				TotalTokens:      event.Usage.InputTokens + event.Usage.OutputTokens,
			}
		}

	case "error":
		if event.Delta != nil && event.Delta.Text != "" {
			return nil, fmt.Errorf("stream error: %s", event.Delta.Text)
		}
	}

	return sc, nil
}

// flushToolCall emits a final tool-call chunk with the fully accumulated name+args.
func (s *messagesStreamReader) flushToolCall(sc *providers.StreamChunk) {
	if s.curToolID != "" && s.curToolName != "" {
		sc.ToolCallID = s.curToolID
		sc.ToolName = s.curToolName
		sc.ToolArgs = s.curToolArgs
		s.curToolID = ""
		s.curToolName = ""
		s.curToolArgs = ""
	}
}

func (s *messagesStreamReader) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.reader.Close()
}
