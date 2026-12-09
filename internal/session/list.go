package session

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Bots/botsmith/internal/llm"
)

// Info is a lightweight summary of one stored session, cheap enough to
// compute for every session on disk (used by the TUI's session picker
// so it doesn't need to fully parse every transcript just to list
// them).
type Info struct {
	ID       string
	Path     string
	ModTime  time.Time
	Preview  string // first user message, truncated; empty if none found
	NumLines int
}

// List returns every session under DefaultDir(), newest first by file
// modification time. A missing sessions directory is not an error --
// it just means there are no sessions yet.
func List() ([]Info, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return ListIn(dir)
}

// ListIn returns every session under dir, newest first. Exported
// separately from List so tests can point it at a temp directory.
func ListIn(dir string) ([]Info, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var infos []Info
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".jsonl")
		path := filepath.Join(dir, e.Name())

		fi, err := e.Info()
		if err != nil {
			continue // skip a session we can't stat rather than fail the whole list
		}

		messages, err := LoadFrom(dir, id)
		if err != nil {
			// A corrupt or partially-written transcript shouldn't hide
			// every other session -- list it with no preview instead.
			infos = append(infos, Info{ID: id, Path: path, ModTime: fi.ModTime()})
			continue
		}

		infos = append(infos, Info{
			ID:       id,
			Path:     path,
			ModTime:  fi.ModTime(),
			Preview:  firstUserPreview(messages),
			NumLines: len(messages),
		})
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].ModTime.After(infos[j].ModTime)
	})
	return infos, nil
}

const previewMaxLen = 72

func firstUserPreview(messages []llm.ChatMessage) string {
	for _, m := range messages {
		if m.Role != llm.RoleUser {
			continue
		}
		text := strings.Join(strings.Fields(m.Content), " ") // collapse whitespace/newlines
		if len(text) > previewMaxLen {
			return text[:previewMaxLen-1] + "\u2026"
		}
		return text
	}
	return ""
}
