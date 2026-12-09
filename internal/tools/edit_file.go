package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// EditFileTool performs a literal, exact-match find/replace within a
// file. It refuses an ambiguous (more than one occurrence) or missing
// match rather than guessing -- no fuzzy matching in the MVP (see
// docs/mvp-plan.md "MVP scope (in)").
type EditFileTool struct{}

type editFileArgs struct {
	Path      string `json:"path"`
	OldString string `json:"old_string"`
	NewString string `json:"new_string"`
}

func (EditFileTool) Name() string { return "edit_file" }

func (EditFileTool) Description() string {
	return "Replace an exact, unique occurrence of old_string with new_string in the file at path. Fails if old_string is missing or appears more than once."
}

func (EditFileTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {"type": "string", "description": "Path to the file to edit."},
			"old_string": {"type": "string", "description": "Exact text to find. Must appear exactly once in the file."},
			"new_string": {"type": "string", "description": "Replacement text."}
		},
		"required": ["path", "old_string", "new_string"]
	}`)
}

func (EditFileTool) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	var args editFileArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("edit_file: invalid arguments: %w", err)
	}
	if args.Path == "" {
		return "", fmt.Errorf("edit_file: \"path\" is required")
	}
	if args.OldString == "" {
		return "", fmt.Errorf("edit_file: \"old_string\" is required")
	}
	if args.OldString == args.NewString {
		return "", fmt.Errorf("edit_file: old_string and new_string are identical, nothing to do")
	}

	info, err := os.Stat(args.Path)
	if err != nil {
		return "", fmt.Errorf("edit_file: %w", err)
	}

	data, err := os.ReadFile(args.Path)
	if err != nil {
		return "", fmt.Errorf("edit_file: %w", err)
	}
	content := string(data)

	count := strings.Count(content, args.OldString)
	switch count {
	case 0:
		return "", fmt.Errorf("edit_file: old_string not found in %s", args.Path)
	case 1:
		// exactly one match, proceed
	default:
		return "", fmt.Errorf("edit_file: old_string is ambiguous: %d matches found in %s, must be unique", count, args.Path)
	}

	updated := strings.Replace(content, args.OldString, args.NewString, 1)
	if err := os.WriteFile(args.Path, []byte(updated), info.Mode()); err != nil {
		return "", fmt.Errorf("edit_file: %w", err)
	}

	return fmt.Sprintf("replaced 1 occurrence in %s", args.Path), nil
}
