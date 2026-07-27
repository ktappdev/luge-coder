package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// formatTime formats a timestamp as HH:MM.
func formatTime(t time.Time) string {
	return t.Format("15:04")
}

// hasCodeBlock checks if content contains triple-backtick code blocks.
func hasCodeBlock(content string) bool {
	return strings.Contains(content, "```")
}

// renderCodeBlock wraps code block content with subtle background.
func renderCodeBlock(content string, width int) string {
	codeStyle := lipgloss.NewStyle().
		Background(ColorBgDark).
		Padding(1, 2).
		MarginTop(1).
		MarginBottom(1)
	wrapped := wrapText(content, width-6)
	return codeStyle.Render(wrapped)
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
