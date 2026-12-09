package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadFileTool_ReadsExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := ReadFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path})

	got, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "hello world" {
		t.Errorf("got %q, want %q", got, "hello world")
	}
}

func TestReadFileTool_MissingFileErrors(t *testing.T) {
	tool := ReadFileTool{}
	args, _ := json.Marshal(map[string]string{"path": "/nonexistent/path/does/not/exist.txt"})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

func TestReadFileTool_MissingPathArgErrors(t *testing.T) {
	tool := ReadFileTool{}
	args, _ := json.Marshal(map[string]string{})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for a missing path argument, got nil")
	}
}
