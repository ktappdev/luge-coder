package ui

import "github.com/darkostanimirovic/agentkit"

// Event messages for bubbletea
type eventMsg struct {
	event agentkit.Event
}

type agentErrMsg struct {
	err error
}

type agentDoneMsg struct{}

type startAgentMsg struct {
	prompt string
}
