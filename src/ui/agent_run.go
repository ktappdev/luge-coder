package ui

import (
	"context"

	"github.com/darkostanimirovic/agentkit"
	tea "github.com/charmbracelet/bubbletea"
)

// startAgent returns a tea.Cmd that runs the agent and sends events.
func (m *model) startAgent(prompt string) tea.Cmd {
	// Recreate eventChan for each agent run to avoid stale channel issues.
	m.eventChan = make(chan agentkit.Event, 100)
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelFunc = cancel

		events := m.agent.Run(ctx, prompt)
		for event := range events {
			m.eventChan <- event
		}
		close(m.eventChan)
		return agentDoneMsg{}
	}
}

// listenEvents returns a tea.Cmd that listens for the next event.
func (m *model) listenEvents() tea.Cmd {
	return func() tea.Msg {
		event, ok := <-m.eventChan
		if !ok {
			return agentDoneMsg{}
		}
		return eventMsg{event: event}
	}
}
