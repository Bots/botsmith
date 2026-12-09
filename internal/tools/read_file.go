package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// ReadFileTool reads the full contents of a file at a given path.
type ReadFileTool struct{}

type readFileArgs struct {
	Path string `json:"path"`
}

func (ReadFileTool) Name() string { return "read_file" }

func (ReadFileTool) Description() string {
	return "Read the full text contents of a file at the given path."
}

func (ReadFileTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {"type": "string", "description": "Path to the file to read."}
		},
		"required": ["path"]
	}`)
}

func (ReadFileTool) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	var args readFileArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("read_file: invalid arguments: %w", err)
	}
	if args.Path == "" {
		return "", fmt.Errorf("read_file: \"path\" is required")
	}

	data, err := os.ReadFile(args.Path)
	if err != nil {
		return "", fmt.Errorf("read_file: %w", err)
	}
	return string(data), nil
}
