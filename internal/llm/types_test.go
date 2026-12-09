package llm

import (
	"encoding/json"
	"reflect"
	"testing"
)

// sampleToolCallResponse is a realistic OpenAI chat completions response
// with a tool call, shaped after OpenAI's own documented example
// (https://platform.openai.com/docs/guides/function-calling): content
// is null because the assistant only returned a tool call, and
// arguments is a JSON-encoded string, not a nested object.
const sampleToolCallResponse = `{
  "id": "chatcmpl-abc123",
  "object": "chat.completion",
  "created": 1699896916,
  "model": "gpt-4o-mini",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": null,
        "tool_calls": [
          {
            "id": "call_abc123",
            "type": "function",
            "function": {
              "name": "get_current_weather",
              "arguments": "{\"location\":\"Boston, MA\"}"
            }
          }
        ]
      },
      "finish_reason": "tool_calls"
    }
  ],
  "usage": {
    "prompt_tokens": 82,
    "completion_tokens": 17,
    "total_tokens": 99
  }
}`

func TestChatResponse_ParsesSampleToolCallPayload(t *testing.T) {
	var resp ChatResponse
	if err := json.Unmarshal([]byte(sampleToolCallResponse), &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if resp.ID != "chatcmpl-abc123" {
		t.Errorf("ID = %q, want chatcmpl-abc123", resp.ID)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("len(Choices) = %d, want 1", len(resp.Choices))
	}
	choice := resp.Choices[0]
	if choice.FinishReason != "tool_calls" {
		t.Errorf("FinishReason = %q, want tool_calls", choice.FinishReason)
	}
	if choice.Message.Content != "" {
		t.Errorf("Content = %q, want empty (null in source)", choice.Message.Content)
	}
	if len(choice.Message.ToolCalls) != 1 {
		t.Fatalf("len(ToolCalls) = %d, want 1", len(choice.Message.ToolCalls))
	}
	tc := choice.Message.ToolCalls[0]
	if tc.ID != "call_abc123" || tc.Function.Name != "get_current_weather" {
		t.Errorf("tool call = %+v, want id=call_abc123 name=get_current_weather", tc)
	}

	// Arguments is an opaque JSON string; the caller decodes it
	// separately into the tool's own argument struct.
	var args struct {
		Location string `json:"location"`
	}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
		t.Fatalf("decoding tool call arguments: %v", err)
	}
	if args.Location != "Boston, MA" {
		t.Errorf("args.Location = %q, want %q", args.Location, "Boston, MA")
	}

	if resp.Usage.TotalTokens != 99 {
		t.Errorf("Usage.TotalTokens = %d, want 99", resp.Usage.TotalTokens)
	}
}

// TestChatResponse_RoundTrip proves struct -> JSON -> struct loses
// nothing: marshal the parsed sample back out and re-parse it, then
// compare against the first parse. This is the shape botsmith actually
// relies on (parse a provider response, later re-serialize it into a
// session transcript line, and parse it back out on --resume).
func TestChatResponse_RoundTrip(t *testing.T) {
	var first ChatResponse
	if err := json.Unmarshal([]byte(sampleToolCallResponse), &first); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	encoded, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var second ChatResponse
	if err := json.Unmarshal(encoded, &second); err != nil {
		t.Fatalf("re-Unmarshal: %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("round trip mismatch:\nfirst:  %+v\nsecond: %+v", first, second)
	}
}

// TestChatRequest_RoundTrip exercises the request-side types (Tools,
// FunctionDef with a raw JSON Schema, Temperature as a nullable
// pointer) through the same struct -> JSON -> struct cycle.
func TestChatRequest_RoundTrip(t *testing.T) {
	temp := 0.2
	first := ChatRequest{
		Model: "gpt-4o-mini",
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: "You are a terse coding agent."},
			{Role: RoleUser, Content: "Read go.mod and report the Go version."},
			{
				Role:    RoleAssistant,
				Content: "",
				ToolCalls: []ToolCall{
					{
						ID:   "call_1",
						Type: "function",
						Function: FunctionCall{
							Name:      "read_file",
							Arguments: `{"path":"go.mod"}`,
						},
					},
				},
			},
			{
				Role:       RoleTool,
				ToolCallID: "call_1",
				Name:       "read_file",
				Content:    "module github.com/Bots/botsmith\n\ngo 1.27.5\n",
			},
		},
		Tools: []ToolDef{
			{
				Type: "function",
				Function: FunctionDef{
					Name:        "read_file",
					Description: "Read a file's contents.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
				},
			},
		},
		Stream:      false,
		Temperature: &temp,
	}

	encoded, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var second ChatRequest
	if err := json.Unmarshal(encoded, &second); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("round trip mismatch:\nfirst:  %+v\nsecond: %+v", first, second)
	}
}
