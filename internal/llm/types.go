// Package llm defines the wire-format types for an OpenAI-compatible
// chat completions API: the lowest common denominator that works
// against OpenAI itself, OpenRouter, and most local inference servers
// (llama.cpp, vLLM) without a second code path.
package llm

import "encoding/json"

// Role values for ChatMessage.Role.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// ChatMessage is one turn in a conversation, matching the OpenAI chat
// completions message shape. Content is omitted (not emitted as null)
// when empty, which happens on an assistant message that only carries
// tool calls.
type ChatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is one function call the model requested.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"` // always "function" today
	Function FunctionCall `json:"function"`
}

// FunctionCall carries the tool name and its arguments. Arguments is a
// JSON-encoded string (not a nested object) per the OpenAI wire format
// -- the caller must json.Unmarshal it separately into the tool's own
// argument struct.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDef describes one tool available to the model, sent in
// ChatRequest.Tools.
type ToolDef struct {
	Type     string      `json:"type"` // always "function" today
	Function FunctionDef `json:"function"`
}

// FunctionDef is the function side of a ToolDef. Parameters is a raw
// JSON Schema object; botsmith's tool registry renders it, this package
// does not interpret it.
type FunctionDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// ChatRequest is the request body for POST /chat/completions.
type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Tools       []ToolDef     `json:"tools,omitempty"`
	Stream      bool          `json:"stream,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
}

// Choice is one completion choice in a ChatResponse. Index 0 is the
// only one botsmith requests (n=1, implicit default), but the field is
// kept so a response that returns more does not fail to parse.
type Choice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

// Usage reports token accounting for a completion.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatResponse is the response body for POST /chat/completions
// (non-streaming; the streaming SSE delta shape is a separate type
// added when the client supports streaming, see docs/mvp-plan.md M7).
type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}
