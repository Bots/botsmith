package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileTool writes (creates or overwrites) a file at a given path,
// creating any missing parent directories.
type WriteFileTool struct{}

type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (WriteFileTool) Name() string { return "write_file" }

func (WriteFileTool) Description() string {
	return "Create or overwrite a file at the given path with the given text content, creating parent directories as needed."
}

func (WriteFileTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {"type": "string", "description": "Path to the file to write."},
			"content": {"type": "string", "description": "Full text content to write."}
		},
		"required": ["path", "content"]
	}`)
}

func (WriteFileTool) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	var args writeFileArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("write_file: invalid arguments: %w", err)
	}
	if args.Path == "" {
		return "", fmt.Errorf("write_file: \"path\" is required")
	}

	if dir := filepath.Dir(args.Path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("write_file: create parent dirs: %w", err)
		}
	}

	if err := os.WriteFile(args.Path, []byte(args.Content), 0o644); err != nil {
		return "", fmt.Errorf("write_file: %w", err)
	}

	return fmt.Sprintf("wrote %d bytes to %s", len(args.Content), args.Path), nil
}
