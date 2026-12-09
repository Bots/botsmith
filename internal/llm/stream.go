package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// streamChunk is one Server-Sent Events "data:" payload from a
// streaming /chat/completions response.
type streamChunk struct {
	Choices []struct {
		Delta struct {
			Role      string `json:"role,omitempty"`
			Content   string `json:"content,omitempty"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id,omitempty"`
				Type     string `json:"type,omitempty"`
				Function struct {
					Name      string `json:"name,omitempty"`
					Arguments string `json:"arguments,omitempty"`
				} `json:"function"`
			} `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason,omitempty"`
	} `json:"choices"`
}

type toolCallAccum struct {
	id        string
	typ       string
	name      strings.Builder
	arguments strings.Builder
}

// CompleteStream performs a streaming POST /chat/completions call
// (Stream is forced to true regardless of req.Stream). onDelta, if
// non-nil, is invoked with each piece of assistant content as it
// arrives, for live terminal output. The final, fully-assembled
// ChatResponse is returned once the stream ends -- callers that don't
// care about live output can pass a nil onDelta and just use the
// return value like Complete.
//
// Only a single choice is supported (botsmith never requests n>1);
// multiple concurrent tool calls within that one choice are
// reassembled correctly by their delta index.
func (c *Client) CompleteStream(ctx context.Context, req ChatRequest, onDelta func(content string)) (*ChatResponse, error) {
	req.Stream = true

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("chat completions stream failed: status %d: %s", resp.StatusCode, string(errBody))
	}

	var (
		role         string
		content      strings.Builder
		finishReason string
		toolOrder    []int
		toolCalls    = make(map[int]*toolCallAccum)
	)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			break
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, fmt.Errorf("decode stream chunk: %w", err)
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Role != "" {
				role = choice.Delta.Role
			}
			if choice.Delta.Content != "" {
				content.WriteString(choice.Delta.Content)
				if onDelta != nil {
					onDelta(choice.Delta.Content)
				}
			}
			for _, tc := range choice.Delta.ToolCalls {
				acc, exists := toolCalls[tc.Index]
				if !exists {
					acc = &toolCallAccum{}
					toolCalls[tc.Index] = acc
					toolOrder = append(toolOrder, tc.Index)
				}
				if tc.ID != "" {
					acc.id = tc.ID
				}
				if tc.Type != "" {
					acc.typ = tc.Type
				}
				if tc.Function.Name != "" {
					acc.name.WriteString(tc.Function.Name)
				}
				if tc.Function.Arguments != "" {
					acc.arguments.WriteString(tc.Function.Arguments)
				}
			}
			if choice.FinishReason != nil {
				finishReason = *choice.FinishReason
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read stream: %w", err)
	}

	if role == "" {
		role = RoleAssistant
	}

	msg := ChatMessage{Role: role, Content: content.String()}
	for _, idx := range toolOrder {
		acc := toolCalls[idx]
		msg.ToolCalls = append(msg.ToolCalls, ToolCall{
			ID:   acc.id,
			Type: acc.typ,
			Function: FunctionCall{
				Name:      acc.name.String(),
				Arguments: acc.arguments.String(),
			},
		})
	}

	return &ChatResponse{
		Model: req.Model,
		Choices: []Choice{{
			Index:        0,
			Message:      msg,
			FinishReason: finishReason,
		}},
	}, nil
}
