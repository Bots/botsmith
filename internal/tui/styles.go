// Package tui implements botsmith's interactive terminal UI: a
// session picker followed by a scrollable, multi-turn chat screen with
// live token streaming, tool-call/result cards, and an inline approval
// modal for shell_exec -- the TUI's answer to cmd/botsmith/approval.go's
// stdin-based prompt, since bubbletea owns stdin while running.
//
// This is additive to the plain one-shot CLI (`botsmith "prompt"`),
// not a replacement: `botsmith tui` launches it. See
// docs/mvp-plan.md's M9 for scope.
package tui

import "github.com/charmbracelet/lipgloss"

// Color palette: a dark, red-accented theme (deliberately styled after
// Hermes's own terminal UI, in red instead of its usual accent color).
var (
	colorRed     = lipgloss.Color("196")
	colorDarkRed = lipgloss.Color("88")
	colorBg      = lipgloss.Color("235")
	colorFg      = lipgloss.Color("252")
	colorDim     = lipgloss.Color("244")
	colorGreen   = lipgloss.Color("114")
	colorYellow  = lipgloss.Color("214")
)

var (
	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("231")).
			Background(colorDarkRed).
			Padding(0, 1)

	StatusBarStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Padding(0, 1)

	FooterStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Padding(0, 1)

	AssistantLabelStyle = lipgloss.NewStyle().Bold(true).Foreground(colorRed)
	UserLabelStyle      = lipgloss.NewStyle().Bold(true).Foreground(colorGreen)

	AssistantBoxStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(colorDarkRed).
				Padding(0, 1).
				MarginBottom(1)

	UserBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(colorGreen).
			Padding(0, 1).
			MarginBottom(1)

	ToolCallBoxStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(colorYellow).
				Foreground(colorYellow).
				Padding(0, 1).
				MarginBottom(1)

	ToolResultBoxStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(colorDim).
				Foreground(colorFg).
				Padding(0, 1).
				MarginBottom(1)

	ErrorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("201"))

	ApprovalModalStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.DoubleBorder()).
				BorderForeground(colorRed).
				Padding(1, 2)

	InputBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(colorDarkRed)

	SpinnerStyle = lipgloss.NewStyle().Foreground(colorRed)

	ListTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("231")).
			Background(colorDarkRed).
			Padding(0, 1)
)
