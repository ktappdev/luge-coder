package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/darkostanimirovic/agentkit"
	"github.com/darkostanimirovic/agentkit/providers"
)

// toAPIRequest converts a provider-agnostic request to OpenAI Responses API format.
func (p *Provider) toAPIRequest(req providers.CompletionRequest) agentkit.ResponseRequest {
	apiReq := agentkit.ResponseRequest{
		Model:             req.Model,
		Instructions:      req.SystemPrompt,
		Temperature:       req.Temperature,
		MaxOutputTokens:   req.MaxTokens,
		TopP:              req.TopP,
		Stream:            req.Stream,
		ParallelToolCalls: req.ParallelToolCalls,
		Store:             req.Store,
		Metadata:          req.Metadata,
		ToolChoice:        req.ToolChoice,
	}

	if len(req.Messages) > 0 {
		apiReq.Input = p.toAPIInput(req.Messages)
	}

	if len(req.Tools) > 0 {
		apiReq.Tools = p.toAPITools(req.Tools)
	}

	if req.ReasoningEffort != "" || req.ReasoningSummary != "" {
		apiReq.Reasoning = &agentkit.ResponseReasoning{
			Effort:  agentkit.ReasoningEffort(req.ReasoningEffort),
			Summary: req.ReasoningSummary,
		}
	}

	return apiReq
}

// toAPIInput converts messages to OpenAI input format.
func (p *Provider) toAPIInput(messages []providers.Message) []any {
	inputs := make([]any, 0, len(messages))

	for _, msg := range messages {
		if msg.ToolCallID != "" {
			inputs = append(inputs, map[string]any{
				"type":    "function_call_output",
				"call_id": msg.ToolCallID,
				"output":  msg.Content,
			})
			continue
		}

		in := map[string]any{"role": string(msg.Role)}

		contentItems := []map[string]any{}
		if msg.Content != "" {
			contentType := "input_text"
			if msg.Role == providers.RoleAssistant {
				contentType = "output_text"
			}
			contentItems = append(contentItems, map[string]any{
				"type": contentType,
				"text": msg.Content,
			})
		}

		if len(contentItems) > 0 {
			in["content"] = contentItems
			inputs = append(inputs, in)
		}

		if msg.Role == providers.RoleAssistant {
			for _, call := range msg.ToolCalls {
				args := ""
				if call.Arguments != nil {
					if data, err := json.Marshal(call.Arguments); err == nil {
						args = string(data)
					}
				}
				inputs = append(inputs, map[string]any{
					"type":      "function_call",
					"name":      call.Name,
					"call_id":   call.ID,
					"arguments": args,
				})
			}
		}
	}

	return inputs
}

// toAPITools converts tools to OpenAI tool format.
func (p *Provider) toAPITools(tools []providers.ToolDefinition) []agentkit.ResponseTool {
	apiTools := make([]agentkit.ResponseTool, len(tools))
	for i, t := range tools {
		apiTools[i] = agentkit.ResponseTool{
			Type:        "function",
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
			Strict:      true,
		}
	}
	return apiTools
}

// fromAPIResponse converts OpenAI API response to provider-agnostic response.
func (p *Provider) fromAPIResponse(resp *agentkit.ResponseObject) *providers.CompletionResponse {
	domainResp := &providers.CompletionResponse{
		ID:    resp.ID,
		Model: resp.Model,
		Created: time.Unix(resp.CreatedAt, 0),
		Usage: providers.TokenUsage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			ReasoningTokens:  resp.Usage.ReasoningTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}

	for _, item := range resp.Output {
		switch item.Type {
		case "message":
			for _, content := range item.Content {
				if content.Type == "output_text" && content.Text != "" {
					domainResp.Content += content.Text
				}
			}
		case "reasoning":
			for _, summary := range item.Summary {
				if summary.Type == "summary_text" && summary.Text != "" {
					domainResp.ReasoningSummary += summary.Text
				}
			}
		case "function_call":
			var args map[string]any
			if item.Arguments != "" {
				json.Unmarshal([]byte(item.Arguments), &args)
			}
			if item.CallID != "" {
				domainResp.ToolCalls = append(domainResp.ToolCalls, providers.ToolCall{
					ID:        item.CallID,
					Name:      item.Name,
					Arguments: args,
				})
			}
		}
	}

	if resp.Status == "completed" {
		if len(domainResp.ToolCalls) > 0 {
			domainResp.FinishReason = providers.FinishReasonToolCalls
		} else {
			domainResp.FinishReason = providers.FinishReasonStop
		}
	} else if resp.Error != nil {
		domainResp.FinishReason = providers.FinishReasonError
	}

	return domainResp
}

// parseAPIError parses an error response from the API.
func (p *Provider) parseAPIError(statusCode int, body []byte) error {
	var errResp struct {
		Error struct {
			Code    interface{} `json:"code"`
			Message string      `json:"message"`
			Type    string      `json:"type"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &errResp); err != nil {
		return fmt.Errorf("API error (status %d): %s", statusCode, string(body))
	}

	return fmt.Errorf("API error (status %d, code %v): %s", statusCode, errResp.Error.Code, errResp.Error.Message)
}

// streamReader parses SSE streaming responses from the Responses API.
type streamReader struct {
	reader  io.ReadCloser
	scanner *bufio.Scanner
	logger  *slog.Logger
	closed  bool
}

func newStreamReader(reader io.ReadCloser, logger *slog.Logger) *streamReader {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	return &streamReader{
		reader:  reader,
		scanner: scanner,
		logger:  logger,
	}
}

func (s *streamReader) Next() (*providers.StreamChunk, error) {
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

		var chunk agentkit.ResponseStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, fmt.Errorf("failed to parse SSE event: %w (data: %s)", err, data)
		}

		return s.parseChunk(&chunk)
	}

	if err := s.scanner.Err(); err != nil {
		return nil, err
	}

	return nil, io.EOF
}

func (s *streamReader) parseChunk(chunk *agentkit.ResponseStreamChunk) (*providers.StreamChunk, error) {
	sc := &providers.StreamChunk{}

	switch chunk.Type {
	case "response.output_text.delta":
		sc.Content = chunk.Delta
	case "response.reasoning_summary_text.delta":
		sc.ReasoningSummary = chunk.Delta
	case "response.function_call_arguments.delta":
		sc.ToolArgs = chunk.Delta
	case "response.function_call_arguments.done":
		sc.ToolCallID = chunk.ItemID
		sc.ToolName = chunk.Name
		sc.ToolArgs = chunk.Arguments
	case "response.output_item.done":
		if chunk.Item != nil && chunk.Item.Type == "function_call" {
			sc.ToolCallID = chunk.Item.CallID
			sc.ToolName = chunk.Item.Name
			sc.ToolArgs = chunk.Item.Arguments
		}
	case "response.done":
		sc.IsComplete = true
		sc.FinishReason = providers.FinishReason(chunk.Response.Status)
		if chunk.Response.Usage.InputTokens > 0 {
			sc.Usage = &providers.TokenUsage{
				PromptTokens:     chunk.Response.Usage.InputTokens,
				CompletionTokens: chunk.Response.Usage.OutputTokens,
				ReasoningTokens:  chunk.Response.Usage.ReasoningTokens,
				TotalTokens:      chunk.Response.Usage.TotalTokens,
			}
		}
	case "error":
		if chunk.Error != nil {
			return nil, fmt.Errorf("stream error: %s", chunk.Error.Message)
		}
	}

	return sc, nil
}

func (s *streamReader) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.reader.Close()
}
