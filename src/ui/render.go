package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// renderHeader renders the top header bar.
func renderHeader(modelName string, apiStyle string, width int) string {
	left := HeaderStyle.Render(" Luge Coder ")
	modelBadge := HeaderModelStyle.Render(fmt.Sprintf(" %s ", modelName))
	apiBadge := lipgloss.NewStyle().
		Foreground(ColorSecondary).
		Background(ColorBgHeader).
		Padding(0, 1).
		Render(fmt.Sprintf(" [%s] ", strings.ToUpper(apiStyle)))

	totalWidth := lipgloss.Width(left) + lipgloss.Width(modelBadge) + lipgloss.Width(apiBadge)
	spacerWidth := max(0, width-totalWidth)
	spacer := lipgloss.NewStyle().
		Background(ColorBgHeader).
		Width(spacerWidth).
		Render("")

	return left + spacer + modelBadge + apiBadge
}

// renderStatusBar renders the bottom status bar.
func renderStatusBar(cwd string, sessionCount int, model string, apiStyle string, width int) string {
	left := StatusKeyStyle.Render(" ⏎ ") +
		StatusStyle.Render("send") +
		StatusStyle.Render("  ") +
		StatusKeyStyle.Render("Ctrl+C ") +
		StatusStyle.Render("quit") +
		StatusStyle.Render("  ") +
		StatusKeyStyle.Render("PgUp/PgDn ") +
		StatusStyle.Render("scroll") +
		StatusStyle.Render("  ") +
		StatusKeyStyle.Render("/help ") +
		StatusStyle.Render("help")

	rights := []string{
		fmt.Sprintf("%s", model),
		fmt.Sprintf("[%s]", strings.ToUpper(apiStyle)),
		fmt.Sprintf("cwd: %s", shortenPath(cwd, 20)),
	}
	right := StatusStyle.Render(strings.Join(rights, " | "))

	spacerWidth := max(0, width-lipgloss.Width(left)-lipgloss.Width(right))
	spacer := lipgloss.NewStyle().
		Width(spacerWidth).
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
	case "thinking":
		return renderThinkingMessage(msg, width)
	default:
		return msg.Content
	}
}

// renderRoleBadge creates a styled role badge.
func renderRoleBadge(role string) string {
	var style lipgloss.Style
	label := strings.ToUpper(role)

	switch role {
	case "user":
		style = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorUser).
			Bold(true).
			Padding(0, 1)
	case "assistant":
		style = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorAssistant).
			Bold(true).
			Padding(0, 1)
	case "tool":
		style = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorTool).
			Bold(true).
			Padding(0, 1)
	case "system":
		style = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorMuted).
			Bold(true).
			Padding(0, 1)
	default:
		style = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorMuted).
			Bold(true).
			Padding(0, 1)
	}

	return style.Render(fmt.Sprintf(" ┃ %s ┃ ", label))
}

func renderUserMessage(msg Message, width int) string {
	badge := renderRoleBadge("user")
	timestamp := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Render(formatTime(msg.Time))
	header := badge + " " + timestamp

	content := msg.Content
	if hasCodeBlock(content) {
		lines := strings.Split(content, "\n")
		var result []string
		inCode := false
		var codeBuf strings.Builder

		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				if inCode {
					result = append(result, renderCodeBlock(codeBuf.String(), width))
					codeBuf.Reset()
				} else {
					inCode = true
				}
			} else if inCode {
				codeBuf.WriteString(line + "\n")
			} else {
				result = append(result, wrapText(line, width-4))
			}
		}
		if inCode && codeBuf.Len() > 0 {
			result = append(result, renderCodeBlock(codeBuf.String(), width))
		}
		content = strings.Join(result, "\n")
	} else {
		content = wrapText(content, width-4)
	}

	text := MessageTextStyle.Render(content)
	return header + "\n" + text
}

func renderAssistantMessage(msg Message, width int) string {
	badge := renderRoleBadge("assistant")
	timestamp := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Render(formatTime(msg.Time))
	header := badge + " " + timestamp

	if msg.Content == "" {
		return header + MessageTextStyle.Render(" (thinking...)")
	}

	content := msg.Content
	if hasCodeBlock(content) {
		lines := strings.Split(content, "\n")
		var result []string
		inCode := false
		var codeBuf strings.Builder

		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				if inCode {
					result = append(result, renderCodeBlock(codeBuf.String(), width))
					codeBuf.Reset()
				} else {
					inCode = true
				}
			} else if inCode {
				codeBuf.WriteString(line + "\n")
			} else {
				result = append(result, wrapText(line, width-4))
			}
		}
		if inCode && codeBuf.Len() > 0 {
			result = append(result, renderCodeBlock(codeBuf.String(), width))
		}
		content = strings.Join(result, "\n")
	} else {
		content = wrapText(content, width-4)
	}

	text := MessageTextStyle.Render(content)
	return header + "\n" + text
}

func renderToolMessage(msg Message, width int) string {
	badge := renderRoleBadge("tool")
	timestamp := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Render(formatTime(msg.Time))
	header := badge + " " + timestamp

	// Handle grouped tool call + result
	content := msg.Content
	lines := strings.Split(content, "\n")
	var rendered []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "▸") {
			rendered = append(rendered, MessageToolStyle.Render("  "+trimmed))
		} else if strings.HasPrefix(trimmed, "→") {
			rendered = append(rendered, lipgloss.NewStyle().
				Foreground(ColorMuted).
				Render("  " + trimmed))
		} else {
			rendered = append(rendered, MessageToolStyle.Render(wrapText(line, width-4)))
		}
	}
	text := strings.Join(rendered, "\n")
	return header + "\n" + text
}

func renderSystemMessage(msg Message, width int) string {
	badge := renderRoleBadge("system")
	timestamp := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Render(formatTime(msg.Time))
	header := badge + " " + timestamp
	text := MessageTextStyle.Render(wrapText(msg.Content, width-4))
	return header + "\n" + text
}

func renderThinkingMessage(msg Message, width int) string {
	badge := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Background(ColorBgDark).
		Padding(0, 1).
		Render(" ┃ THINKING ┃ ")
	timestamp := lipgloss.NewStyle().Foreground(ColorMuted).Render(formatTime(msg.Time))
	header := badge + " " + timestamp
	text := lipgloss.NewStyle().
		Foreground(ColorMuted).
		Italic(true).
		PaddingLeft(2).
		Render(wrapText(msg.Content, width-4))
	return header + "\n" + text
}

// renderMessages renders the message log, showing the latest within height.
func renderMessages(messages []Message, height int, width int, scrollOffset int) string {
	if len(messages) == 0 {
		return MessageTextStyle.Render("Welcome to luge! Type your request below.")
	}

	var rendered []string
	for i, msg := range messages {
		rendered = append(rendered, renderMessage(msg, width))
		// Add separator between messages (except after last)
		if i < len(messages)-1 {
			sep := lipgloss.NewStyle().
				Foreground(ColorBorder).
				Render(strings.Repeat("─", max(0, width-2)))
			rendered = append(rendered, sep)
		}
	}

	// Join all messages with single newline for accurate line counting
	all := strings.Join(rendered, "\n")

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

// renderScrollIndicator renders a scroll position indicator.
func renderScrollIndicator(linesAbove int, width int) string {
	if linesAbove <= 0 {
		return ""
	}
	text := fmt.Sprintf("↑ %d lines above", linesAbove)
	return lipgloss.NewStyle().
		Foreground(ColorMuted).
		Italic(true).
		Width(width).
		Align(lipgloss.Center).
		Render(text)
}

// renderInputBox renders the input area.
func renderInputBox(input string, cursorPos int, width int) string {
	prompt := lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Render("▶ ")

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

// renderHelpOverlay renders the help overlay.
func renderHelpOverlay(width, height int) string {
	keybindings := []string{
		"  ⏎  Submit input",
		"  Ctrl+C  Quit",
		"  PgUp/PgDn  Scroll messages",
		"  /clear  Clear message log",
		"  /quit, /q  Exit luge",
		"  /model <name>  Switch model",
		"  /help  Show help",
		"  ?  Toggle help",
	}

	content := strings.Join(keybindings, "\n")

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(1, 2).
		Width(min(width-4, 50))

	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorSecondary).
		Render(" Keybindings ")

	footer := HelpStyle.Render(" Press any key to dismiss ")

	rendered := title + "\n\n" + content + "\n\n" + footer
	boxed := box.Render(rendered)

	// Center vertically
	lines := strings.Split(boxed, "\n")
	totalLines := len(lines)
	startLine := max(0, (height-totalLines)/2-2)

	var result []string
	for i := 0; i < startLine; i++ {
		result = append(result, "")
	}
	result = append(result, lines...)

	return strings.Join(result, "\n")
}


