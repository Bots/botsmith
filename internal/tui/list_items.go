package tui

import (
	"fmt"
	"time"

	"github.com/Bots/botsmith/internal/session"
)

// sessionItem is one existing, resumable session in the picker list.
type sessionItem struct {
	info session.Info
}

func (i sessionItem) Title() string {
	if i.info.Preview != "" {
		return i.info.Preview
	}
	return i.info.ID
}

func (i sessionItem) Description() string {
	age := time.Since(i.info.ModTime).Round(time.Second)
	return fmt.Sprintf("%s  *  %d messages  *  %s ago", i.info.ID, i.info.NumLines, age)
}

func (i sessionItem) FilterValue() string { return i.info.Preview + " " + i.info.ID }

// newSessionItem is the picker's always-present "start fresh" entry.
type newSessionItem struct{}

func (newSessionItem) Title() string       { return "+ New session" }
func (newSessionItem) Description() string { return "Start a fresh conversation" }
func (newSessionItem) FilterValue() string { return "new session" }
