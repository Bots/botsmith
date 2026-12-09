package tui

import (
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
)

// redGlamourStyle is a minimal glamour stylesheet in the same red
// accent as the rest of the TUI (styles.go), used to render finished
// assistant markdown (headers, code blocks, lists) the way Claude
// Code renders its own replies -- plain text, not boxed, with
// structure coming from typography rather than borders.
var redGlamourStyle = ansi.StyleConfig{
	Document: ansi.StyleBlock{
		StylePrimitive: ansi.StylePrimitive{},
		Margin:         uintPtr(0),
	},
	Heading: ansi.StyleBlock{
		StylePrimitive: ansi.StylePrimitive{
			Color:     strPtr("196"),
			Bold:      boolPtr(true),
			BlockSuffix: "\n",
		},
	},
	H1: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: strPtr("196"), Bold: boolPtr(true)}},
	H2: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: strPtr("196"), Bold: boolPtr(true)}},
	H3: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: strPtr("88"), Bold: boolPtr(true)}},
	Text: ansi.StylePrimitive{},
	Emph: ansi.StylePrimitive{Italic: boolPtr(true)},
	Strong: ansi.StylePrimitive{Bold: boolPtr(true), Color: strPtr("196")},
	Link: ansi.StylePrimitive{Color: strPtr("196"), Underline: boolPtr(true)},
	LinkText: ansi.StylePrimitive{Color: strPtr("196")},
	Code: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: strPtr("214"), BackgroundColor: strPtr("236")}},
	CodeBlock: ansi.StyleCodeBlock{
		StyleBlock: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{Color: strPtr("252"), BackgroundColor: strPtr("235")},
			Margin:         uintPtr(1),
		},
	},
	List: ansi.StyleList{
		StyleBlock: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{}},
	},
	Item:         ansi.StylePrimitive{BlockPrefix: "- "},
	BlockQuote:   ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: strPtr("244"), Italic: boolPtr(true)}},
	HorizontalRule: ansi.StylePrimitive{Color: strPtr("88")},
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
func uintPtr(u uint) *uint    { return &u }

// renderMarkdown renders finished assistant text as markdown in the
// red theme, word-wrapped to width. Falls back to the raw text
// (trimmed) if glamour fails to build a renderer for any reason --
// markdown rendering is a nice-to-have, never a reason to lose a
// reply.
func renderMarkdown(text string, width int) string {
	if width < 20 {
		width = 20
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(redGlamourStyle),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return strings.TrimSpace(text)
	}
	out, err := r.Render(text)
	if err != nil {
		return strings.TrimSpace(text)
	}
	return strings.TrimRight(out, "\n")
}
