package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// handleSlashCommand handles /commands in the input.
func (m *model) handleSlashCommand(input string) (tea.Model, tea.Cmd) {
	parts := strings.Fields(input)
	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "/quit", "/q", "/exit":
		m.quitting = true
		return m, tea.Quit

	case "/clear":
		m.messages = nil
		m.scrollOff = 0
		return m, nil

	case "/help", "/?":
		m.showHelp = true
		return m, nil

	case "/model":
		if len(parts) < 2 {
			m.addMessage("system", "Usage: /model <model-name>")
		} else {
			m.config.Model = parts[1]
			m.addMessage("system", fmt.Sprintf("Model switched to %s (display only — restart to apply)", parts[1]))
		}
		return m, nil

	default:
		m.addMessage("system", fmt.Sprintf("Unknown command: %s (type /help for available commands)", cmd))
		return m, nil
	}
}
