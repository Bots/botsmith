// Package session implements append-only JSONL transcript persistence
// for a conversation, so a killed botsmith process loses at most the
// in-flight turn, not the whole session, and --resume can reload it.
package session

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Bots/botsmith/internal/llm"
)

// Transcript is an append-only JSONL writer, one llm.ChatMessage per
// line. Every Append is fsync'd before returning, so a message is
// durable on disk by the time the caller moves on -- not just sitting
// in an in-process buffer that a killed process would lose.
type Transcript struct {
	file *os.File
	path string
}

// DefaultDir returns ~/.botsmith/sessions, the production session
// storage location. Tests should use OpenIn/LoadFrom with a temp dir
// directly instead of touching the real home directory.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("session: resolve home directory: %w", err)
	}
	return filepath.Join(home, ".botsmith", "sessions"), nil
}

// NewID generates a sortable, collision-resistant session identifier:
// a UTC timestamp plus a short random hex suffix.
func NewID() string {
	ts := time.Now().UTC().Format("20060102_150405")
	suffix := make([]byte, 3)
	_, _ = rand.Read(suffix) // crypto/rand.Read on the stdlib reader never errors in practice
	return ts + "_" + hex.EncodeToString(suffix)
}

func pathFor(dir, id string) string {
	return filepath.Join(dir, id+".jsonl")
}

// Open opens (creating if needed) the transcript for id under
// DefaultDir(), ready to Append.
func Open(id string) (*Transcript, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return OpenIn(dir, id)
}

// OpenIn opens (creating if needed) the transcript for id under dir,
// ready to Append. Exported separately from Open so tests can point it
// at a temp directory instead of the real home directory.
func OpenIn(dir, id string) (*Transcript, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("session: create sessions dir: %w", err)
	}
	path := pathFor(dir, id)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("session: open transcript: %w", err)
	}
	return &Transcript{file: f, path: path}, nil
}

// Append writes one message as a JSON line and fsyncs before
// returning.
func (t *Transcript) Append(msg llm.ChatMessage) error {
	line, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("session: marshal message: %w", err)
	}
	line = append(line, '\n')
	if _, err := t.file.Write(line); err != nil {
		return fmt.Errorf("session: write message: %w", err)
	}
	if err := t.file.Sync(); err != nil {
		return fmt.Errorf("session: fsync transcript: %w", err)
	}
	return nil
}

// Path returns the on-disk path of this transcript.
func (t *Transcript) Path() string { return t.path }

// Close closes the underlying file. Safe to skip in a crash scenario --
// Append already fsyncs each line, so an unclosed handle does not lose
// data.
func (t *Transcript) Close() error {
	return t.file.Close()
}

// Load reads every message from the transcript for id under
// DefaultDir().
func Load(id string) ([]llm.ChatMessage, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return LoadFrom(dir, id)
}

// LoadFrom reads every message from the transcript for id under dir.
func LoadFrom(dir, id string) ([]llm.ChatMessage, error) {
	path := pathFor(dir, id)
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("session: open transcript %s: %w", id, err)
	}
	defer f.Close()

	var messages []llm.ChatMessage
	scanner := bufio.NewScanner(f)
	// a session can accumulate large tool-result lines (e.g. a big
	// file read echoed back); raise the scanner's line limit well past
	// bufio's 64KiB default rather than silently truncating.
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg llm.ChatMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			return nil, fmt.Errorf("session: parse transcript %s: %w", id, err)
		}
		messages = append(messages, msg)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("session: read transcript %s: %w", id, err)
	}
	return messages, nil
}
