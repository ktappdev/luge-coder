package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/darkostanimirovic/agentkit/providers"
)

// chatStreamReader parses SSE chunks from the Chat Completions streaming endpoint.
type chatStreamReader struct {
	reader  io.ReadCloser
	scanner *bufio.Scanner
	logger  *slog.Logger
	closed  bool

	// Accumulators for tool calls (Chat Completions streams them across chunks)
	curToolIndex int
	curToolID    string
	curToolName  string
	curToolArgs  string
}

func newChatStreamReader(reader io.ReadCloser, logger *slog.Logger) *chatStreamReader {
	if logger == nil {
		logger = slog.Default()
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	return &chatStreamReader{
		reader:  reader,
		scanner: scanner,
		logger:  logger,
	}
}

func (s *chatStreamReader) Next() (*providers.StreamChunk, error) {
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

		var chunk chatCompletionStreamChunk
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

func (s *chatStreamReader) parseChunk(chunk *chatCompletionStreamChunk) (*providers.StreamChunk, error) {
	if len(chunk.Choices) == 0 {
		return &providers.StreamChunk{}, nil
	}

	delta := chunk.Choices[0].Delta
	finishReason := chunk.Choices[0].FinishReason
	sc := &providers.StreamChunk{}

	// Text content delta
	if delta.Content != "" {
		sc.Content = delta.Content
	}

	// Tool call deltas
	for _, tcDelta := range delta.ToolCalls {
		if tcDelta.ID != "" {
			// New tool call starting — flush any previous one
			s.flushToolCall(sc)
			s.curToolIndex = tcDelta.Index
			s.curToolID = tcDelta.ID
			s.curToolName = ""
			s.curToolArgs = ""
		}
		if tcDelta.Function.Name != "" {
			s.curToolName = tcDelta.Function.Name
		}
		if tcDelta.Function.Arguments != "" {
			s.curToolArgs += tcDelta.Function.Arguments
			sc.ToolArgs = tcDelta.Function.Arguments
			sc.ToolCallID = s.curToolID
			sc.ToolName = s.curToolName
		}
	}

	// Stream finished
	if finishReason != "" {
		s.flushToolCall(sc)
		sc.IsComplete = true
		switch finishReason {
		case "tool_calls":
			sc.FinishReason = providers.FinishReasonToolCalls
		case "stop":
			sc.FinishReason = providers.FinishReasonStop
		case "length":
			sc.FinishReason = providers.FinishReasonLength
		default:
			sc.FinishReason = providers.FinishReasonStop
		}
	}

	return sc, nil
}

// flushToolCall emits a final tool-call chunk with the fully accumulated name+args.
func (s *chatStreamReader) flushToolCall(sc *providers.StreamChunk) {
	if s.curToolID != "" && s.curToolName != "" {
		sc.ToolCallID = s.curToolID
		sc.ToolName = s.curToolName
		sc.ToolArgs = s.curToolArgs
		s.curToolID = ""
		s.curToolName = ""
		s.curToolArgs = ""
	}
}

func (s *chatStreamReader) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.reader.Close()
}
