package session

import (
	"testing"

	"github.com/Bots/botsmith/internal/llm"
)

func TestTranscript_AppendAndLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	id := "test-session"

	tr, err := OpenIn(dir, id)
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}

	want := []llm.ChatMessage{
		{Role: llm.RoleSystem, Content: "be helpful"},
		{Role: llm.RoleUser, Content: "hello"},
		{Role: llm.RoleAssistant, Content: "hi there"},
	}
	for _, msg := range want {
		if err := tr.Append(msg); err != nil {
			t.Fatalf("Append(%+v): %v", msg, err)
		}
	}
	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got, err := LoadFrom(dir, id)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("len(got) = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Role != want[i].Role || got[i].Content != want[i].Content {
			t.Errorf("message %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTranscript_Append_DurableWithoutExplicitClose(t *testing.T) {
	// Simulates a killed process: Append fsyncs each line, so the data
	// must be fully readable even if Close is never called.
	dir := t.TempDir()
	id := "no-close"

	tr, err := OpenIn(dir, id)
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}

	for i := 0; i < 5; i++ {
		if err := tr.Append(llm.ChatMessage{Role: llm.RoleUser, Content: "msg"}); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	// deliberately no tr.Close() here

	got, err := LoadFrom(dir, id)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("len(got) = %d, want 5", len(got))
	}
}

func TestTranscript_Append_ToolCallRoundTrips(t *testing.T) {
	dir := t.TempDir()
	id := "tool-call-session"

	tr, err := OpenIn(dir, id)
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}
	msg := llm.ChatMessage{
		Role: llm.RoleAssistant,
		ToolCalls: []llm.ToolCall{
			{ID: "call_1", Type: "function", Function: llm.FunctionCall{Name: "read_file", Arguments: `{"path":"go.mod"}`}},
		},
	}
	if err := tr.Append(msg); err != nil {
		t.Fatalf("Append: %v", err)
	}
	_ = tr.Close()

	got, err := LoadFrom(dir, id)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if len(got) != 1 || len(got[0].ToolCalls) != 1 {
		t.Fatalf("got = %+v", got)
	}
	if got[0].ToolCalls[0].Function.Name != "read_file" {
		t.Errorf("tool call name = %q, want read_file", got[0].ToolCalls[0].Function.Name)
	}
}

func TestLoadFrom_MissingSessionReturnsError(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadFrom(dir, "does-not-exist"); err == nil {
		t.Fatal("expected an error loading a session that was never created, got nil")
	}
}

func TestNewID_ReturnsUniqueNonEmptyIDs(t *testing.T) {
	a := NewID()
	b := NewID()
	if a == "" || b == "" {
		t.Fatal("expected non-empty IDs")
	}
	if a == b {
		t.Errorf("expected two calls to NewID to differ, got %q twice", a)
	}
}
