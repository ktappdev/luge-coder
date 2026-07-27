package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/darkostanimirovic/agentkit"

	"luge/src/config"
)

// model is the main bubbletea model for the TUI.
type model struct {
	width       int
	height      int
	agent       *agentkit.Agent
	config      *config.Config
	messages    []Message
	input       textinput.Model
	spinner     spinner.Model
	scrollOff   int
	streaming    bool
	streamBuf    strings.Builder
	toolBuf      strings.Builder
	thinkingLive string
	err          error
	quitting    bool
	cwd         string
	eventChan   chan agentkit.Event
	cancelFunc  context.CancelFunc
	showHelp    bool
}

// NewModel creates a new TUI model.
func NewModel(ag *agentkit.Agent, cfg *config.Config) *model {
	ti := textinput.New()
	ti.Placeholder = "Type your request..."
	ti.Focus()
	ti.CharLimit = 10240

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(ColorPrimary)

	cwd := cfg.WorkingDir
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	return &model{
		agent:     ag,
		config:    cfg,
		input:     ti,
		spinner:   sp,
		cwd:       cwd,
		eventChan: make(chan agentkit.Event, 100),
	}
}

// Init implements tea.Model.
func (m *model) Init() tea.Cmd {
	return tea.Batch(
		textinput.Blink,
		m.spinner.Tick,
	)
}

// Update implements tea.Model.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.showHelp {
			// Any key dismisses help overlay
			m.showHelp = false
			return m, nil
		}
		return m.handleKey(msg)

	case eventMsg:
		return m.handleEvent(msg.event)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case agentErrMsg:
		m.err = msg.err
		m.streaming = false
		m.addMessage("system", fmt.Sprintf("Error: %v", msg.err))
		return m, nil

	case agentDoneMsg:
		m.streaming = false
		m.thinkingLive = ""
		// Safety: commit stream if not already in messages
		if m.streamBuf.Len() > 0 && (len(m.messages) == 0 || m.messages[len(m.messages)-1].Role != "assistant") {
			m.addMessage("assistant", m.streamBuf.String())
		}
		m.streamBuf.Reset()
		// Flush any remaining thinking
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

	case tea.KeyUp:
		m.scrollUp()
		return m, nil

	case tea.KeyDown:
		m.scrollDown()
		return m, nil

	case tea.KeyEnter:
		return m.handleSubmit()

	default:
		// Forward keys to text input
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

// handleEvent processes an agentkit event.
func (m *model) handleEvent(event agentkit.Event) (tea.Model, tea.Cmd) {
	switch event.Type {
	case agentkit.EventTypeThinkingChunk, agentkit.EventTypeReasoningChunk:
		if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
			m.toolBuf.WriteString(chunk)
			m.thinkingLive = m.toolBuf.String()
		}

	case agentkit.EventTypeResponseChunk:
		if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
			// Clear thinking when response starts
			m.thinkingLive = ""
			m.streamBuf.WriteString(chunk)
			// Update last assistant message in real-time
			m.updateStreamMessage()
		}

	case agentkit.EventTypeActionDetected:
		if desc, ok := event.Data["description"].(string); ok {
			toolName := "tool"
			if name, ok := event.Data["tool"].(string); ok {
				toolName = name
			}
			// Clear thinking on tool call
			m.thinkingLive = ""
			// Flush stream buffer first
			if m.streamBuf.Len() > 0 {
				m.addMessage("assistant", m.streamBuf.String())
				m.streamBuf.Reset()
			}
			m.addMessage("tool", fmt.Sprintf("▸ %s: %s", toolName, desc))
		}

	case agentkit.EventTypeActionResult:
		if desc, ok := event.Data["description"].(string); ok {
			result := fmt.Sprintf("  → %s", desc)
			if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == "tool" {
				m.messages[len(m.messages)-1].Content += "\n" + result
			} else {
				m.addMessage("tool", result)
			}
		}

	case agentkit.EventTypeFinalOutput:
		if response, ok := event.Data["response"].(string); ok {
			m.streamBuf.WriteString(response)
			m.updateStreamMessage()
		}

	case agentkit.EventTypeError:
		if errStr, ok := event.Data["error"].(string); ok {
			m.thinkingLive = ""
			m.addMessage("system", fmt.Sprintf("Error: %s", errStr))
		}
	}

	// Continue listening for more events if still streaming
	if m.streaming {
		return m, m.listenEvents()
	}
	return m, nil
}

// updateStreamMessage updates the last assistant message with current stream content.
func (m *model) updateStreamMessage() {
	if m.streamBuf.Len() == 0 {
		return
	}
	content := m.streamBuf.String()
	if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == "assistant" {
		m.messages[len(m.messages)-1].Content = content
	} else {
		m.addMessage("assistant", content)
	}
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
	viewport := max(2, m.height-5)
	m.scrollOff -= viewport / 2
}

// scrollDown scrolls the message view down (toward most recent).
func (m *model) scrollDown() {
	viewport := max(2, m.height-5)
	m.scrollOff += viewport / 2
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

	// Show help overlay if active
	if m.showHelp {
		return renderHelpOverlay(m.width, m.height)
	}

	// Fixed heights: header(1) + input(3 with border) + status(1) = 5
	const fixedHeight = 5
	msgHeight := max(1, m.height-fixedHeight)

	// Header
	header := renderHeader(m.config.Model, m.config.APIStyle, m.width)

	// Build message list with live content
	var msgs []Message
	msgs = append(msgs, m.messages...)

	// Add live thinking if present
	if m.thinkingLive != "" && m.streaming {
		msgs = append(msgs, Message{
			Role:    "thinking",
			Content: m.thinkingLive,
			Time:    time.Now(),
		})
	}

	// Add spinner if streaming but no content yet
	if m.streaming && m.streamBuf.Len() == 0 && m.thinkingLive == "" {
		if len(msgs) == 0 || msgs[len(msgs)-1].Role != "system" {
			msgs = append(msgs, Message{
				Role:    "system",
				Content: m.spinner.View() + " thinking...",
				Time:    time.Now(),
			})
		}
	}

	// Render messages with scroll indicator
	var msgContent string
	if m.scrollOff < 0 {
		indicator := renderScrollIndicator(-m.scrollOff, m.width-2)
		msgLines := renderMessages(msgs, msgHeight-1, m.width-2, m.scrollOff)
		msgContent = indicator + "\n" + msgLines
	} else {
		msgContent = renderMessages(msgs, msgHeight, m.width-2, m.scrollOff)
	}
	// Enforce exact height constraint
	msgContent = lipgloss.NewStyle().Height(msgHeight).Render(msgContent)

	// Input and status
	inputView := renderInputBox(m.input.Value(), m.input.Position(), m.width-2)
	statusView := renderStatusBar(m.cwd, 0, m.config.Model, m.config.APIStyle, m.width)

	// Join all sections with proper layout
	body := lipgloss.JoinVertical(lipgloss.Left, header, msgContent, inputView, statusView)
	return body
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
