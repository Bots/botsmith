package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxMentionMatches = 8

// mentionMatches lists filesystem entries completing query (the text
// typed after the last "@" in the input, e.g. "internal/tu" for
// "@internal/tu"). It only completes the final path segment --
// "internal/tu" lists entries inside "internal/" starting with "tu",
// matching how most @-file-mention UIs (Claude Code included) behave.
// Directories are suffixed with "/" so the user can keep typing into
// them. Errors (e.g. the directory doesn't exist) just yield no
// matches -- autocomplete failing silently beats it crashing the TUI.
func mentionMatches(query string) []string {
	dir, prefix := filepath.Split(query)
	searchDir := dir
	if searchDir == "" {
		searchDir = "."
	}

	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil
	}

	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue // hide dotfiles unless the user is explicitly typing one
		}
		if prefix != "" && !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			continue
		}
		full := dir + name
		if e.IsDir() {
			full += "/"
		}
		matches = append(matches, full)
	}
	sort.Strings(matches)
	if len(matches) > maxMentionMatches {
		matches = matches[:maxMentionMatches]
	}
	return matches
}

// activeMention returns the "@query" text trailing the end of value,
// and true, if the input currently ends in an open @-mention (an "@"
// with no whitespace between it and the end of the string). Mention
// completion is intentionally tail-only -- see model.go's Update for
// why that scope cut keeps textarea cursor handling simple.
func activeMention(value string) (query string, ok bool) {
	at := strings.LastIndex(value, "@")
	if at == -1 {
		return "", false
	}
	tail := value[at+1:]
	if strings.ContainsAny(tail, " \t\n") {
		return "", false
	}
	return tail, true
}
