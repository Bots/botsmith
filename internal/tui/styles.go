// Package tui implements botsmith's interactive terminal UI: a plain
// scrolling transcript (no boxes/borders, by design -- see model.go)
// styled after Claude Code's own CLI look, in red instead of its
// usual accent color. Slash commands (/new, /resume, /sessions,
// /model, /clear, /help, /quit) replace a separate picker screen, and
// an @-mention does file-path autocomplete in the input.
package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorRed     = lipgloss.Color("196")
	colorDarkRed = lipgloss.Color("88")
	colorDim     = lipgloss.Color("244")
	colorYellow  = lipgloss.Color("214")
)

var (
	// PromptStyle colors the "> " the user types after; UserTextStyle
	// colors the user's own echoed input line -- the only "chrome"
	// around input, matching Claude Code's bare prompt rather than a
	// bordered box.
	PromptStyle   = lipgloss.NewStyle().Bold(true).Foreground(colorRed)
	UserTextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	ToolBulletStyle = lipgloss.NewStyle().Bold(true).Foreground(colorRed)
	ToolNameStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	ToolArgsStyle   = lipgloss.NewStyle().Foreground(colorDim)
	ToolResultStyle = lipgloss.NewStyle().Foreground(colorDim)

	ApprovalPromptStyle = lipgloss.NewStyle().Bold(true).Foreground(colorYellow)
	ApprovalAnswerStyle = lipgloss.NewStyle().Foreground(colorDim).Italic(true)

	ErrorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("201"))

	StatusStyle    = lipgloss.NewStyle().Foreground(colorDim)
	StatusModel    = lipgloss.NewStyle().Foreground(colorDarkRed)
	SpinnerStyle   = lipgloss.NewStyle().Foreground(colorRed)
	SystemMsgStyle = lipgloss.NewStyle().Foreground(colorDim).Italic(true)

	MentionMatchStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	MentionSelectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Background(colorDarkRed).Bold(true)

	SetupLabelStyle   = lipgloss.NewStyle().Bold(true).Foreground(colorRed)
	SetupFocusedLabel = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(colorDarkRed).Padding(0, 1)
)
