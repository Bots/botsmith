package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileTool_WritesNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")

	tool := WriteFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "content": "some content"})

	result, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result == "" {
		t.Error("expected a non-empty result message")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading written file: %v", err)
	}
	if string(got) != "some content" {
		t.Errorf("file content = %q, want %q", string(got), "some content")
	}
}

func TestWriteFileTool_CreatesMissingParentDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "deeper", "out.txt")

	tool := WriteFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "content": "x"})

	if _, err := tool.Run(context.Background(), args); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file to exist at %s: %v", path, err)
	}
}

func TestWriteFileTool_OverwritesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := WriteFileTool{}
	args, _ := json.Marshal(map[string]string{"path": path, "content": "new"})

	if _, err := tool.Run(context.Background(), args); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading file: %v", err)
	}
	if string(got) != "new" {
		t.Errorf("file content = %q, want %q", string(got), "new")
	}
}

func TestWriteFileTool_MissingPathArgErrors(t *testing.T) {
	tool := WriteFileTool{}
	args, _ := json.Marshal(map[string]string{"content": "x"})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for a missing path argument, got nil")
	}
}
