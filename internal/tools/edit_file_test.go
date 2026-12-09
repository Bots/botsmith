package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestEditFileTool_ReplacesUniqueMatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := EditFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "old_string": "world", "new_string": "there"})

	if _, err := tool.Run(context.Background(), args); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading file: %v", err)
	}
	if string(got) != "hello there" {
		t.Errorf("file content = %q, want %q", string(got), "hello there")
	}
}

func TestEditFileTool_AmbiguousMatchErrorsAndLeavesFileUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	original := "foo bar foo"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := EditFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "old_string": "foo", "new_string": "baz"})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for an ambiguous (2-occurrence) match, got nil")
	}

	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("reading file: %v", readErr)
	}
	if string(got) != original {
		t.Errorf("file was modified despite an ambiguous match: got %q, want unchanged %q", string(got), original)
	}
}

func TestEditFileTool_NoMatchErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := EditFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "old_string": "missing", "new_string": "x"})

	if _, err := tool.Run(context.Background(), args); err == nil {
		t.Fatal("expected an error when old_string is not found, got nil")
	}
}

func TestEditFileTool_MissingFileErrors(t *testing.T) {
	tool := EditFileTool{}
	args, _ := json.Marshal(map[string]string{"path": "/nonexistent/f.txt", "old_string": "a", "new_string": "b"})

	if _, err := tool.Run(context.Background(), args); err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

func TestEditFileTool_IdenticalOldAndNewErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := EditFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "old_string": "world", "new_string": "world"})

	if _, err := tool.Run(context.Background(), args); err == nil {
		t.Fatal("expected an error when old_string equals new_string, got nil")
	}
}
