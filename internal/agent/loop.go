// Package agent implements botsmith's core loop: build messages, call
// the model, dispatch any requested tool calls, append the results, and
// repeat until the model answers with no further tool calls.
//
// The loop intentionally contains no planning, retry, or review logic --
// that belongs in the model's own tool use (and later, skills), not
// hardcoded here. See docs/mvp-plan.md's "Architecture" section.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/tools"
)

// defaultMaxTurns bounds how many model-call/tool-dispatch round trips a
// single Run performs before giving up. Without a cap, a model that
// never stops requesting tools (or a buggy tool that always "succeeds"
// into another tool call) would loop forever.
const defaultMaxTurns = 25

// ChatCompleter is the subset of llm.Client that the loop depends on.
// Defined as an interface (rather than depending on *llm.Client
// directly) so tests can script a fixed sequence of responses with a
// fake, instead of hitting a real HTTP endpoint.
type ChatCompleter interface {
	Complete(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error)
}

// StreamingChatCompleter is a ChatCompleter that can also stream
// content deltas as they arrive. *llm.Client implements this. The loop
// type-asserts for it on every call and falls back to plain Complete
// when the configured Client doesn't support streaming (e.g. the fakes
// used in this package's own tests) -- so streaming is purely additive
// and never required.
type StreamingChatCompleter interface {
	ChatCompleter
	CompleteStream(ctx context.Context, req llm.ChatRequest, onDelta func(content string)) (*llm.ChatResponse, error)
}

// Agent runs the core loop against a ChatCompleter and a tool Registry.
type Agent struct {
	Client   ChatCompleter
	Tools    *tools.Registry
	Model    string
	Output   io.Writer // receives streamed/final assistant text
	MaxTurns int       // 0 means defaultMaxTurns

	// OnMessage, if set, is called once for every message appended to
	// the conversation during Run/Continue (including the initial
	// system message, if any), in order. The CLI layer uses this to
	// persist each turn to a session.Transcript as it happens, rather
	// than only at the end -- see docs/mvp-plan.md M6/M7.
	OnMessage func(llm.ChatMessage)
}

// New builds an Agent. If output is nil, assistant text is discarded
// (useful for tests that only care about the returned messages).
func New(client ChatCompleter, registry *tools.Registry, model string, output io.Writer) *Agent {
	if output == nil {
		output = io.Discard
	}
	return &Agent{
		Client:   client,
		Tools:    registry,
		Model:    model,
		Output:   output,
		MaxTurns: defaultMaxTurns,
	}
}

func (a *Agent) emit(msg llm.ChatMessage) {
	if a.OnMessage != nil {
		a.OnMessage(msg)
	}
}

// Run starts a fresh conversation: an optional system message followed
// by userPrompt, then loops to completion. It is a thin wrapper around
// Continue for the common "new session" case.
func (a *Agent) Run(ctx context.Context, systemPrompt, userPrompt string) ([]llm.ChatMessage, error) {
	var history []llm.ChatMessage
	if systemPrompt != "" {
		sysMsg := llm.ChatMessage{Role: llm.RoleSystem, Content: systemPrompt}
		history = append(history, sysMsg)
		a.emit(sysMsg)
	}
	return a.Continue(ctx, history, userPrompt)
}

// Continue appends userPrompt to an existing message history (e.g.
// loaded from a resumed session.Transcript) and loops to completion.
// Unlike Run, it does not emit the history messages themselves via
// OnMessage -- callers pass in history that is already persisted
// (loaded from disk); only messages created during this call are
// emitted.
func (a *Agent) Continue(ctx context.Context, history []llm.ChatMessage, userPrompt string) ([]llm.ChatMessage, error) {
	messages := make([]llm.ChatMessage, len(history), len(history)+8)
	copy(messages, history)

	appendMsg := func(m llm.ChatMessage) {
		messages = append(messages, m)
		a.emit(m)
	}

	appendMsg(llm.ChatMessage{Role: llm.RoleUser, Content: userPrompt})

	maxTurns := a.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultMaxTurns
	}

	for turn := 0; turn < maxTurns; turn++ {
		req := llm.ChatRequest{
			Model:    a.Model,
			Messages: messages,
			Tools:    a.Tools.ToolDefs(),
		}

		resp, err := a.complete(ctx, req)
		if err != nil {
			return messages, fmt.Errorf("agent: model call failed: %w", err)
		}
		if len(resp.Choices) == 0 {
			return messages, fmt.Errorf("agent: model returned no choices")
		}

		assistantMsg := resp.Choices[0].Message
		appendMsg(assistantMsg)

		if len(assistantMsg.ToolCalls) == 0 {
			// Streaming already wrote the content to a.Output
			// incrementally; non-streaming prints it here instead.
			if _, streaming := a.Client.(StreamingChatCompleter); !streaming {
				fmt.Fprintln(a.Output, assistantMsg.Content)
			} else {
				fmt.Fprintln(a.Output)
			}
			return messages, nil
		}

		for _, call := range assistantMsg.ToolCalls {
			appendMsg(a.dispatch(ctx, call))
		}
	}

	return messages, fmt.Errorf("agent: exceeded max turns (%d) without a final answer", maxTurns)
}

// complete calls the streaming path when the configured Client supports
// it (printing content deltas to a.Output as they arrive), otherwise
// falls back to a plain non-streaming Complete.
func (a *Agent) complete(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	if sc, ok := a.Client.(StreamingChatCompleter); ok {
		return sc.CompleteStream(ctx, req, func(delta string) {
			fmt.Fprint(a.Output, delta)
		})
	}
	return a.Client.Complete(ctx, req)
}

// dispatch runs one tool call and wraps its result (or error) as the
// "tool" role message to feed back to the model. A failure here (unknown
// tool name, or the tool itself returning an error) is reported to the
// model as the tool's result text, not as a Go error that aborts the
// loop -- the model gets a chance to react to it (retry differently,
// give up, ask the user, etc.) rather than the whole run crashing on one
// bad tool call.
func (a *Agent) dispatch(ctx context.Context, call llm.ToolCall) llm.ChatMessage {
	tool, ok := a.Tools.Get(call.Function.Name)
	if !ok {
		return llm.ChatMessage{
			Role:       llm.RoleTool,
			ToolCallID: call.ID,
			Content:    fmt.Sprintf("error: unknown tool %q", call.Function.Name),
		}
	}

	result, err := tool.Run(ctx, json.RawMessage(call.Function.Arguments))
	if err != nil {
		return llm.ChatMessage{
			Role:       llm.RoleTool,
			ToolCallID: call.ID,
			Content:    fmt.Sprintf("error: %v", err),
		}
	}

	return llm.ChatMessage{
		Role:       llm.RoleTool,
		ToolCallID: call.ID,
		Content:    result,
	}
}
