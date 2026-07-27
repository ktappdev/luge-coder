package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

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

// renderHeader renders the top header bar.
func renderHeader(modelName string, width int) string {
	left := HeaderStyle.Render(" Luge Coder")
	right := HeaderModelStyle.Render(fmt.Sprintf(" [%s] ", modelName))
	spacer := lipgloss.NewStyle().
		Background(ColorBgHeader).
		Width(max(0, width-lipgloss.Width(left)-lipgloss.Width(right))).
		Render("")

	return left + spacer + right
}

// renderStatusBar renders the bottom status bar.
func renderStatusBar(cwd string, sessionCount int, width int) string {
	left := StatusKeyStyle.Render(" ⏎ ") +
		StatusStyle.Render("send") +
		StatusStyle.Render("  ") +
		StatusKeyStyle.Render("Ctrl+C ") +
		StatusStyle.Render("quit") +
		StatusStyle.Render("  ") +
		StatusKeyStyle.Render("PgUp/PgDn ") +
		StatusStyle.Render("scroll")

	right := StatusStyle.Render(fmt.Sprintf("sessions: %d | cwd: %s", sessionCount, shortenPath(cwd, 30)))
	spacer := lipgloss.NewStyle().
		Width(max(0, width-lipgloss.Width(left)-lipgloss.Width(right))).
		Render("")

	return left + spacer + right
}

// renderMessage renders a single chat message.
func renderMessage(msg Message, width int) string {
	switch msg.Role {
	case "user":
		return renderUserMessage(msg, width)
	case "assistant":
		return renderAssistantMessage(msg, width)
	case "tool":
		return renderToolMessage(msg, width)
	case "system":
		return renderSystemMessage(msg, width)
	default:
		return msg.Content
	}
}

func renderUserMessage(msg Message, width int) string {
	header := MessageUserStyle.Render("you:")
	text := MessageTextStyle.Render(wrapText(msg.Content, width-8))
	return header + "\n" + text
}

func renderAssistantMessage(msg Message, width int) string {
	header := MessageAssistantStyle.Render("assistant:")
	if msg.Content == "" {
		return header + MessageTextStyle.Render(" (thinking...)")
	}
	text := MessageTextStyle.Render(wrapText(msg.Content, width-14))
	return header + "\n" + text
}

func renderToolMessage(msg Message, width int) string {
	prefix := MessageToolStyle.Render("  ⚙  ")
	text := MessageToolStyle.Render(wrapText(msg.Content, width-6))
	return prefix + text
}

func renderSystemMessage(msg Message, width int) string {
	return MessageTextStyle.Render(msg.Content)
}

// renderMessages renders the message log, showing the latest within height.
func renderMessages(messages []Message, height int, width int, scrollOffset int) string {
	if len(messages) == 0 {
		return MessageTextStyle.Render("Welcome to luge! Type your request below.")
	}

	var rendered []string
	for _, msg := range messages {
		rendered = append(rendered, renderMessage(msg, width))
	}

	// Join all messages
	all := strings.Join(rendered, "\n\n")

	// Split into lines and apply scrolling
	lines := strings.Split(all, "\n")
	totalLines := len(lines)

	start := 0
	if totalLines > height {
		start = totalLines - height + scrollOffset
		if start < 0 {
			start = 0
		}
		if start > totalLines-height {
			start = totalLines - height
		}
	}

	end := min(totalLines, start+height)
	if start >= totalLines {
		return ""
	}

	return strings.Join(lines[start:end], "\n")
}

// renderInputBox renders the input area.
func renderInputBox(input string, cursorPos int, width int) string {
	prompt := lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Render("> ")

	display := input
	if cursorPos > len(display) {
		cursorPos = len(display)
	}

	left := display[:cursorPos]
	cursor := "│"
	right := ""
	if cursorPos < len(display) {
		right = display[cursorPos:]
	}

	inputLine := prompt +
		lipgloss.NewStyle().Foreground(lipgloss.Color("#CDD6F4")).Render(left) +
		lipgloss.NewStyle().Foreground(ColorPrimary).Bold(true).Render(cursor) +
		lipgloss.NewStyle().Foreground(lipgloss.Color("#CDD6F4")).Render(right)

	return InputBoxStyle.Width(width - 2).Render(inputLine)
}

// wrapText wraps text to fit within the given width.
func wrapText(text string, maxWidth int) string {
	if maxWidth <= 0 {
		return text
	}

	var result []string
	for _, paragraph := range strings.Split(text, "\n") {
		if len(paragraph) <= maxWidth {
			result = append(result, paragraph)
			continue
		}

		words := strings.Fields(paragraph)
		var line []string
		lineLen := 0

		for _, word := range words {
			if lineLen+len(word)+len(line) > maxWidth {
				result = append(result, strings.Join(line, " "))
				line = []string{word}
				lineLen = len(word)
			} else {
				line = append(line, word)
				lineLen += len(word)
			}
		}
		if len(line) > 0 {
			result = append(result, strings.Join(line, " "))
		}
	}

	return strings.Join(result, "\n")
}

// shortenPath truncates a path to fit within maxLen, showing the end.
func shortenPath(path string, maxLen int) string {
	if len(path) <= maxLen {
		return path
	}
	return "..." + path[len(path)-maxLen+3:]
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
