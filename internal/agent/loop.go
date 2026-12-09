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

// Agent runs the core loop against a ChatCompleter and a tool Registry.
type Agent struct {
	Client   ChatCompleter
	Tools    *tools.Registry
	Model    string
	Output   io.Writer // receives the model's final answer text
	MaxTurns int       // 0 means defaultMaxTurns
}

// New builds an Agent. If output is nil, final answer text is discarded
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

// Run executes the loop for one user prompt and returns the full
// message history (system + user + every assistant/tool turn), or an
// error if the model call failed or the turn cap was hit.
func (a *Agent) Run(ctx context.Context, systemPrompt, userPrompt string) ([]llm.ChatMessage, error) {
	var messages []llm.ChatMessage
	if systemPrompt != "" {
		messages = append(messages, llm.ChatMessage{Role: llm.RoleSystem, Content: systemPrompt})
	}
	messages = append(messages, llm.ChatMessage{Role: llm.RoleUser, Content: userPrompt})

	maxTurns := a.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultMaxTurns
	}

	for turn := 0; turn < maxTurns; turn++ {
		resp, err := a.Client.Complete(ctx, llm.ChatRequest{
			Model:    a.Model,
			Messages: messages,
			Tools:    a.Tools.ToolDefs(),
		})
		if err != nil {
			return messages, fmt.Errorf("agent: model call failed: %w", err)
		}
		if len(resp.Choices) == 0 {
			return messages, fmt.Errorf("agent: model returned no choices")
		}

		assistantMsg := resp.Choices[0].Message
		messages = append(messages, assistantMsg)

		if len(assistantMsg.ToolCalls) == 0 {
			fmt.Fprintln(a.Output, assistantMsg.Content)
			return messages, nil
		}

		for _, call := range assistantMsg.ToolCalls {
			messages = append(messages, a.dispatch(ctx, call))
		}
	}

	return messages, fmt.Errorf("agent: exceeded max turns (%d) without a final answer", maxTurns)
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
