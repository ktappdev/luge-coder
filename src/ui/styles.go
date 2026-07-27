package ui

import "github.com/charmbracelet/lipgloss"

// Colors
var (
	ColorPrimary    = lipgloss.Color("#7C3AED") // purple
	ColorSecondary  = lipgloss.Color("#06B6D4") // cyan
	ColorMuted      = lipgloss.Color("#6B7280") // gray
	ColorSuccess    = lipgloss.Color("#10B981") // green
	ColorError      = lipgloss.Color("#EF4444") // red
	ColorTool       = lipgloss.Color("#F59E0B") // amber
	ColorUser       = lipgloss.Color("#3B82F6") // blue
	ColorAssistant  = lipgloss.Color("#8B5CF6") // violet
	ColorBgDark     = lipgloss.Color("#1E1E2E")
	ColorBgHeader   = lipgloss.Color("#181825")
	ColorBgStatus   = lipgloss.Color("#11111B")
	ColorBorder     = lipgloss.Color("#45475A")
)

// Component styles
var (
	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(ColorBgHeader).
			Padding(0, 1)

	HeaderModelStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorSecondary).
				Background(ColorBgHeader).
				Padding(0, 1)

	MessageUserStyle = lipgloss.NewStyle().
				Foreground(ColorUser).
				Bold(true)

	MessageAssistantStyle = lipgloss.NewStyle().
				Foreground(ColorAssistant)

	MessageToolStyle = lipgloss.NewStyle().
				Foreground(ColorTool).
				Italic(true)

	MessageTextStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#CDD6F4")).
				PaddingLeft(2)

	StatusStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Background(ColorBgStatus).
			Padding(0, 1)

	StatusKeyStyle = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Background(ColorBgStatus).
			Bold(true)

	InputBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1).
			Foreground(lipgloss.Color("#CDD6F4"))

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorError).
			Bold(true)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorSuccess).
			Bold(true)

	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Italic(true)
)
