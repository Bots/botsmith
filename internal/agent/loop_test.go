package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/tools"
)

// fakeClient scripts a fixed sequence of ChatResponses, one per call to
// Complete, and records every request it received.
type fakeClient struct {
	responses []*llm.ChatResponse
	requests  []llm.ChatRequest
	i         int
}

func (f *fakeClient) Complete(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	f.requests = append(f.requests, req)
	if f.i >= len(f.responses) {
		return nil, context.DeadlineExceeded // any error; scripted responses exhausted
	}
	resp := f.responses[f.i]
	f.i++
	return resp, nil
}

// fakeTool records whether it was invoked and returns a scripted result.
type fakeTool struct {
	name   string
	called *bool
}

func (f fakeTool) Name() string            { return f.name }
func (f fakeTool) Description() string     { return "fake tool " + f.name }
func (f fakeTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (f fakeTool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	*f.called = true
	return "fake tool result", nil
}

func assistantToolCallMsg(toolCallID, toolName, args string) llm.ChatMessage {
	return llm.ChatMessage{
		Role: llm.RoleAssistant,
		ToolCalls: []llm.ToolCall{
			{ID: toolCallID, Type: "function", Function: llm.FunctionCall{Name: toolName, Arguments: args}},
		},
	}
}

func TestAgent_Run_OneToolCallThenFinalAnswer(t *testing.T) {
	var called bool
	registry := tools.NewRegistry()
	if err := registry.Register(fakeTool{name: "fake_tool", called: &called}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	client := &fakeClient{responses: []*llm.ChatResponse{
		{Choices: []llm.Choice{{Message: assistantToolCallMsg("call_1", "fake_tool", `{"x":1}`)}}},
		{Choices: []llm.Choice{{Message: llm.ChatMessage{Role: llm.RoleAssistant, Content: "final answer"}}}},
	}}

	var out bytes.Buffer
	ag := New(client, registry, "test-model", &out)

	messages, err := ag.Run(context.Background(), "be helpful", "do the thing")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !called {
		t.Error("expected fake_tool to have been invoked, it was not")
	}
	if !strings.Contains(out.String(), "final answer") {
		t.Errorf("expected Output to contain the final answer, got: %q", out.String())
	}

	// system, user, assistant(tool call), tool(result), assistant(final)
	if len(messages) != 5 {
		t.Fatalf("len(messages) = %d, want 5: %+v", len(messages), messages)
	}
	if messages[0].Role != llm.RoleSystem {
		t.Errorf("messages[0].Role = %q, want system", messages[0].Role)
	}
	if messages[3].Role != llm.RoleTool || messages[3].ToolCallID != "call_1" {
		t.Errorf("messages[3] = %+v, want tool role with ToolCallID call_1", messages[3])
	}
	if messages[3].Content != "fake tool result" {
		t.Errorf("messages[3].Content = %q, want %q", messages[3].Content, "fake tool result")
	}

	if len(client.requests) != 2 {
		t.Fatalf("len(client.requests) = %d, want 2", len(client.requests))
	}
	// the second request must include the tool result from the first
	// round trip, proving state carries forward correctly.
	secondReqMsgs := client.requests[1].Messages
	if secondReqMsgs[len(secondReqMsgs)-1].Content != "fake tool result" {
		t.Errorf("second request's last message = %+v, want the tool result", secondReqMsgs[len(secondReqMsgs)-1])
	}
}

func TestAgent_Run_NoToolCallsReturnsImmediately(t *testing.T) {
	registry := tools.NewRegistry()
	client := &fakeClient{responses: []*llm.ChatResponse{
		{Choices: []llm.Choice{{Message: llm.ChatMessage{Role: llm.RoleAssistant, Content: "no tools needed"}}}},
	}}

	var out bytes.Buffer
	ag := New(client, registry, "test-model", &out)

	messages, err := ag.Run(context.Background(), "", "hello")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(messages) != 2 { // user + assistant, no system prompt given
		t.Fatalf("len(messages) = %d, want 2: %+v", len(messages), messages)
	}
	if len(client.requests) != 1 {
		t.Errorf("len(client.requests) = %d, want 1", len(client.requests))
	}
}

func TestAgent_Run_UnknownToolReportsErrorToModelNotAsGoError(t *testing.T) {
	registry := tools.NewRegistry() // no tools registered

	client := &fakeClient{responses: []*llm.ChatResponse{
		{Choices: []llm.Choice{{Message: assistantToolCallMsg("call_1", "does_not_exist", `{}`)}}},
		{Choices: []llm.Choice{{Message: llm.ChatMessage{Role: llm.RoleAssistant, Content: "ok, moving on"}}}},
	}}

	ag := New(client, registry, "test-model", nil)

	messages, err := ag.Run(context.Background(), "", "do something")
	if err != nil {
		t.Fatalf("Run returned an error for an unknown tool, want it reported in-band to the model: %v", err)
	}

	var toolMsg *llm.ChatMessage
	for i := range messages {
		if messages[i].Role == llm.RoleTool {
			toolMsg = &messages[i]
			break
		}
	}
	if toolMsg == nil {
		t.Fatal("expected a tool-role message reporting the unknown tool error")
	}
	if !strings.Contains(toolMsg.Content, "does_not_exist") {
		t.Errorf("tool error message = %q, want it to mention the unknown tool name", toolMsg.Content)
	}
}

func TestAgent_Run_ExceedingMaxTurnsReturnsError(t *testing.T) {
	registry := tools.NewRegistry()
	var called bool
	_ = registry.Register(fakeTool{name: "loop_tool", called: &called})

	// a client that always asks for another tool call, never finishing
	responses := make([]*llm.ChatResponse, 0, 10)
	for i := 0; i < 10; i++ {
		responses = append(responses, &llm.ChatResponse{
			Choices: []llm.Choice{{Message: assistantToolCallMsg("call_n", "loop_tool", `{}`)}},
		})
	}
	client := &fakeClient{responses: responses}

	ag := New(client, registry, "test-model", nil)
	ag.MaxTurns = 3

	_, err := ag.Run(context.Background(), "", "never stop")
	if err == nil {
		t.Fatal("expected an error when the model never stops requesting tools, got nil")
	}
	if len(client.requests) != 3 {
		t.Errorf("len(client.requests) = %d, want 3 (MaxTurns)", len(client.requests))
	}
}
