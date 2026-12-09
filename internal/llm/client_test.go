package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient_Complete_SendsAuthAndParsesResponse(t *testing.T) {
	var gotAuth, gotMethod, gotPath string
	var gotReq ChatRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotMethod = r.Method
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("server: decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-test",
			"object": "chat.completion",
			"created": 1700000000,
			"model": "test-model",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "hi there"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8}
		}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "test-key", HTTPClient: server.Client()}

	req := ChatRequest{
		Model:    "test-model",
		Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}},
	}

	resp, err := client.Complete(context.Background(), req)
	if err != nil {
		t.Fatalf("Complete returned error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer test-key")
	}
	if gotReq.Model != "test-model" || len(gotReq.Messages) != 1 || gotReq.Messages[0].Content != "hello" {
		t.Errorf("server received unexpected request: %+v", gotReq)
	}

	if resp.ID != "chatcmpl-test" {
		t.Errorf("resp.ID = %q, want chatcmpl-test", resp.ID)
	}
	if len(resp.Choices) != 1 || resp.Choices[0].Message.Content != "hi there" {
		t.Fatalf("resp.Choices = %+v", resp.Choices)
	}
	if resp.Usage.TotalTokens != 8 {
		t.Errorf("resp.Usage.TotalTokens = %d, want 8", resp.Usage.TotalTokens)
	}
}

func TestClient_Complete_NonOKStatusReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error": "invalid api key"}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "bad-key", HTTPClient: server.Client()}

	_, err := client.Complete(context.Background(), ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "x"}}})
	if err == nil {
		t.Fatal("expected an error for a 401 response, got nil")
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Run("missing API key returns error", func(t *testing.T) {
		t.Setenv("BOTSMITH_API_KEY", "")
		t.Setenv("BOTSMITH_BASE_URL", "")
		_, err := NewClientFromEnv()
		if err == nil {
			t.Fatal("expected error when BOTSMITH_API_KEY is unset, got nil")
		}
	})

	t.Run("defaults base URL when unset", func(t *testing.T) {
		t.Setenv("BOTSMITH_API_KEY", "k")
		t.Setenv("BOTSMITH_BASE_URL", "")
		c, err := NewClientFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.BaseURL != DefaultBaseURL {
			t.Errorf("BaseURL = %q, want %q", c.BaseURL, DefaultBaseURL)
		}
	})

	t.Run("honors explicit base URL", func(t *testing.T) {
		t.Setenv("BOTSMITH_API_KEY", "k")
		t.Setenv("BOTSMITH_BASE_URL", "https://example.test/v1")
		c, err := NewClientFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.BaseURL != "https://example.test/v1" {
			t.Errorf("BaseURL = %q, want https://example.test/v1", c.BaseURL)
		}
	})
}
