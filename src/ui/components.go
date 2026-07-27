package ui

import "time"

// Message represents a chat message.
type Message struct {
	Role    string // "user", "assistant", "tool", "system"
	Content string
	Time    time.Time
}

// ToolCall represents a tool invocation.
type ToolCall struct {
	Name string
	Args string
}
