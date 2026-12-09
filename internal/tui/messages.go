package tui

import "github.com/Bots/botsmith/internal/llm"

// deltaMsg is one streamed content fragment from the agent loop's
// Output writer (see streamwriter.go), forwarded into the chat
// viewport as it arrives rather than only at the end of a turn.
type deltaMsg string

// appendMsg carries one full message the agent loop appended to the
// conversation (system/user/assistant/tool) -- the same event
// cmd/botsmith/main.go uses to persist a session.Transcript, reused
// here to drive the live chat view as the loop progresses, not just
// when a turn finishes.
type appendMsg struct {
	msg llm.ChatMessage
}

// turnDoneMsg signals one call to Agent.Run/Continue has returned,
// carrying the updated full message history (for the next turn's
// Continue call) and any error.
type turnDoneMsg struct {
	history []llm.ChatMessage
	err     error
}

// approvalRequestMsg asks the chat screen to show a yes/no modal for
// a shell_exec call. resp is answered exactly once by the key handler
// (true = allow) and read by the blocked agent goroutine in
// approver.decide.
type approvalRequestMsg struct {
	command string
	resp    chan bool
}
