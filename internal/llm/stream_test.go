package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Wire-shape helpers for building valid stream chunk JSON in tests
// without hand-counting braces in literal strings.
type testFunctionDelta struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}
type testToolCallDelta struct {
	Index    int               `json:"index"`
	ID       string            `json:"id,omitempty"`
	Type     string            `json:"type,omitempty"`
	Function testFunctionDelta `json:"function"`
}
type testDelta struct {
	Role      string              `json:"role,omitempty"`
	Content   string              `json:"content,omitempty"`
	ToolCalls []testToolCallDelta `json:"tool_calls,omitempty"`
}
type testChoice struct {
	Delta        testDelta `json:"delta"`
	FinishReason *string   `json:"finish_reason,omitempty"`
}
type testChunk struct {
	Choices []testChoice `json:"choices"`
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal test chunk: %v", err)
	}
	return string(b)
}

func strPtr(s string) *string { return &s }

// sseServer returns an httptest.Server that streams the given raw SSE
// "data: ..." lines (already formatted, one per call) with a blank
// line after each, flushing after every write so the client sees them
// incrementally rather than all at once.
func sseServer(t *testing.T, lines []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}
		bw := bufio.NewWriter(w)
		for _, line := range lines {
			fmt.Fprintf(bw, "data: %s\n\n", line)
			_ = bw.Flush()
			flusher.Flush()
		}
	}))
}

func TestClient_CompleteStream_AccumulatesContentAndCallsOnDelta(t *testing.T) {
	server := sseServer(t, []string{
		`{"choices":[{"delta":{"role":"assistant","content":"Hel"}}]}`,
		`{"choices":[{"delta":{"content":"lo"}}]}`,
		`{"choices":[{"delta":{"content":" world"},"finish_reason":"stop"}]}`,
		"[DONE]",
	})
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client()}

	var deltas []string
	resp, err := client.CompleteStream(context.Background(), ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}}, func(d string) {
		deltas = append(deltas, d)
	})
	if err != nil {
		t.Fatalf("CompleteStream: %v", err)
	}

	if got := strings.Join(deltas, ""); got != "Hello world" {
		t.Errorf("deltas joined = %q, want %q", got, "Hello world")
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("len(resp.Choices) = %d, want 1", len(resp.Choices))
	}
	if resp.Choices[0].Message.Content != "Hello world" {
		t.Errorf("final content = %q, want %q", resp.Choices[0].Message.Content, "Hello world")
	}
	if resp.Choices[0].Message.Role != RoleAssistant {
		t.Errorf("role = %q, want assistant", resp.Choices[0].Message.Role)
	}
	if resp.Choices[0].FinishReason != "stop" {
		t.Errorf("finish_reason = %q, want stop", resp.Choices[0].FinishReason)
	}
}

func TestClient_CompleteStream_ReassemblesToolCallByIndex(t *testing.T) {
	chunk1 := testChunk{Choices: []testChoice{{Delta: testDelta{
		Role:      RoleAssistant,
		ToolCalls: []testToolCallDelta{{Index: 0, ID: "call_1", Type: "function", Function: testFunctionDelta{Name: "read_"}}},
	}}}}
	chunk2 := testChunk{Choices: []testChoice{{Delta: testDelta{
		ToolCalls: []testToolCallDelta{{Index: 0, Function: testFunctionDelta{Name: "file", Arguments: `{"pa`}}},
	}}}}
	chunk3 := testChunk{Choices: []testChoice{{
		Delta:        testDelta{ToolCalls: []testToolCallDelta{{Index: 0, Function: testFunctionDelta{Arguments: `th":"go.mod"}`}}}},
		FinishReason: strPtr("tool_calls"),
	}}}

	server := sseServer(t, []string{
		mustJSON(t, chunk1),
		mustJSON(t, chunk2),
		mustJSON(t, chunk3),
		"[DONE]",
	})
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client()}

	resp, err := client.CompleteStream(context.Background(), ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "read go.mod"}}}, nil)
	if err != nil {
		t.Fatalf("CompleteStream: %v", err)
	}

	msg := resp.Choices[0].Message
	if len(msg.ToolCalls) != 1 {
		t.Fatalf("len(ToolCalls) = %d, want 1: %+v", len(msg.ToolCalls), msg.ToolCalls)
	}
	tc := msg.ToolCalls[0]
	if tc.ID != "call_1" {
		t.Errorf("tc.ID = %q, want call_1", tc.ID)
	}
	if tc.Function.Name != "read_file" {
		t.Errorf("tc.Function.Name = %q, want read_file", tc.Function.Name)
	}
	if tc.Function.Arguments != `{"path":"go.mod"}` {
		t.Errorf("tc.Function.Arguments = %q, want %q", tc.Function.Arguments, `{"path":"go.mod"}`)
	}
}

func TestClient_CompleteStream_NonOKStatusReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "bad", HTTPClient: server.Client()}

	_, err := client.CompleteStream(context.Background(), ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "x"}}}, nil)
	if err == nil {
		t.Fatal("expected an error for a 401 response, got nil")
	}
}
