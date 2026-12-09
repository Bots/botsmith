package config

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	want := Config{APIKey: "sk-test-123", BaseURL: "https://openrouter.ai/api/v1", Model: "openai/gpt-4o-mini"}
	if err := SaveTo(path, want); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got == nil {
		t.Fatal("LoadFrom returned nil, want the saved config")
	}
	if *got != want {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
}

func TestLoadFromMissingFile(t *testing.T) {
	got, err := LoadFrom(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err != nil {
		t.Fatalf("LoadFrom on a missing file should not error, got: %v", err)
	}
	if got != nil {
		t.Fatalf("got %+v, want nil for a missing file", got)
	}
}
