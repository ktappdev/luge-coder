package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/darkostanimirovic/agentkit"

	"luge/src/config"
)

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

// model is the main bubbletea model for the TUI.
type model struct {
	width       int
	height      int
	agent       *agentkit.Agent
	config      *config.Config
	messages    []Message
	input       textinput.Model
	scrollOff   int
	streaming   bool
	streamBuf   strings.Builder
	toolBuf     strings.Builder
	err         error
	quitting    bool
	cwd         string
	eventChan   chan agentkit.Event
	cancelFunc  context.CancelFunc
}

// NewModel creates a new TUI model.
func NewModel(ag *agentkit.Agent, cfg *config.Config) *model {
	ti := textinput.New()
	ti.Placeholder = "Type your request..."
	ti.Focus()
	ti.CharLimit = 10240

	cwd := cfg.WorkingDir
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	return &model{
		agent:     ag,
		config:    cfg,
		input:     ti,
		cwd:       cwd,
		eventChan: make(chan agentkit.Event, 100),
	}
}

// Init implements tea.Model.
func (m *model) Init() tea.Cmd {
	return textinput.Blink
}

// Update implements tea.Model.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case eventMsg:
		return m.handleEvent(msg.event)

	case agentErrMsg:
		m.err = msg.err
		m.streaming = false
		m.addMessage("system", fmt.Sprintf("Error: %v", msg.err))
		return m, nil

	case agentDoneMsg:
		m.streaming = false
		// Flush any remaining stream buffer
		if m.streamBuf.Len() > 0 {
			m.addMessage("assistant", m.streamBuf.String())
			m.streamBuf.Reset()
		}
		if m.toolBuf.Len() > 0 {
			m.addMessage("tool", m.toolBuf.String())
			m.toolBuf.Reset()
		}
		return m, nil

	case startAgentMsg:
		return m, m.startAgent(msg.prompt)
	}

	return m, nil
}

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

// handleKey processes keyboard input.
func (m *model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		m.quitting = true
		if m.cancelFunc != nil {
			m.cancelFunc()
		}
		return m, tea.Quit

	case tea.KeyPgUp:
		m.scrollUp()
		return m, nil

	case tea.KeyPgDown:
		m.scrollDown()
		return m, nil

	case tea.KeyEnter:
		return m.handleSubmit()

	default:
		// Forward other keys to text input
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
}

// handleSubmit processes the submitted input.
func (m *model) handleSubmit() (tea.Model, tea.Cmd) {
	input := strings.TrimSpace(m.input.Value())
	if input == "" {
		return m, nil
	}

	// Handle slash commands
	if strings.HasPrefix(input, "/") {
		return m.handleSlashCommand(input)
	}

	// Add user message
	m.addMessage("user", input)
	m.input.SetValue("")
	m.scrollOff = 0
	m.streaming = true
	m.streamBuf.Reset()
	m.toolBuf.Reset()

	return m, tea.Batch(
		m.startAgent(input),
		m.listenEvents(),
	)
}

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

	case "/help":
		helpText := `Available commands:
  /clear          Clear message log
  /quit, /q       Exit luge
  /model <name>   Switch model (display only — restart to apply)
  /help           Show this help

Keybindings:
  Enter       Submit input
  Ctrl+C      Quit
  PgUp/PgDn   Scroll messages`
		m.addMessage("system", helpText)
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

// handleEvent processes an agentkit event.
func (m *model) handleEvent(event agentkit.Event) (tea.Model, tea.Cmd) {
	switch event.Type {
	case agentkit.EventTypeThinkingChunk:
		if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
			m.toolBuf.WriteString(chunk)
		}

	case agentkit.EventTypeReasoningChunk:
		if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
			m.toolBuf.WriteString(chunk)
		}

	case agentkit.EventTypeResponseChunk:
		if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
			m.streamBuf.WriteString(chunk)
		}

	case agentkit.EventTypeActionDetected:
		if desc, ok := event.Data["description"].(string); ok {
			toolName := "tool"
			if name, ok := event.Data["tool"].(string); ok {
				toolName = name
			}
			// Flush stream buffer first
			if m.streamBuf.Len() > 0 {
				m.addMessage("assistant", m.streamBuf.String())
				m.streamBuf.Reset()
			}
			m.addMessage("tool", fmt.Sprintf("%s: %s", toolName, desc))
		}

	case agentkit.EventTypeActionResult:
		if desc, ok := event.Data["description"].(string); ok {
			m.addMessage("tool", fmt.Sprintf("result: %s", desc))
		}

	case agentkit.EventTypeFinalOutput:
		if response, ok := event.Data["response"].(string); ok {
			m.streamBuf.WriteString(response)
		}

	case agentkit.EventTypeError:
		if errStr, ok := event.Data["error"].(string); ok {
			m.addMessage("system", fmt.Sprintf("Error: %s", errStr))
		}
	}

	// Continue listening for more events if still streaming
	if m.streaming {
		return m, m.listenEvents()
	}
	return m, nil
}

// addMessage appends a message to the log.
func (m *model) addMessage(role, content string) {
	m.messages = append(m.messages, Message{
		Role:    role,
		Content: content,
		Time:    time.Now(),
	})
}

// scrollUp scrolls the message view up (show older content).
func (m *model) scrollUp() {
	m.scrollOff -= 10
}

// scrollDown scrolls the message view down (toward most recent).
func (m *model) scrollDown() {
	m.scrollOff += 10
	if m.scrollOff > 0 {
		m.scrollOff = 0
	}
}

// View implements tea.Model.
func (m *model) View() string {
	if m.quitting {
		return ""
	}

	if m.width == 0 || m.height == 0 {
		return "Initializing..."
	}

	var sections []string

	// Header (1 line)
	sections = append(sections, renderHeader(m.config.Model, m.width))

	// Message area (fills available space)
	msgHeight := m.height - 4 // header + input + status + borders
	msgView := renderMessages(m.messages, msgHeight, m.width-2, m.scrollOff)
	sections = append(sections, msgView)

	// Input box (3 lines)
	inputView := renderInputBox(m.input.Value(), m.input.Position(), m.width-2)
	sections = append(sections, inputView)

	// Status bar (1 line)
	statusView := renderStatusBar(m.cwd, 0, m.width)
	sections = append(sections, statusView)

	return strings.Join(sections, "\n")
}

// Run starts the bubbletea TUI program.
func Run(ag *agentkit.Agent, cfg *config.Config) error {
	p := tea.NewProgram(
		NewModel(ag, cfg),
		tea.WithAltScreen(),
	)

	_, err := p.Run()
	return err
}
