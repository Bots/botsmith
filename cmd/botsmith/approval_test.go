package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestApprovalGatedShellExec_RunsOnYes(t *testing.T) {
	stdin := strings.NewReader("y\n")
	var stdout bytes.Buffer
	gate := newApprovalGatedShellExec(stdin, &stdout, false)

	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	result, err := gate.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result, "hi") {
		t.Errorf("expected the command to actually run, got: %q", result)
	}
	if !strings.Contains(stdout.String(), "echo hi") {
		t.Errorf("expected the prompt to echo the command, got: %q", stdout.String())
	}
}

func TestApprovalGatedShellExec_DeclinesOnNo(t *testing.T) {
	stdin := strings.NewReader("n\n")
	var stdout bytes.Buffer
	gate := newApprovalGatedShellExec(stdin, &stdout, false)

	args, _ := json.Marshal(map[string]string{"command": "rm -rf /tmp/whatever"})
	_, err := gate.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error when the user declines, got nil")
	}
}

func TestApprovalGatedShellExec_DeclinesOnEmptyInput(t *testing.T) {
	stdin := strings.NewReader("\n")
	var stdout bytes.Buffer
	gate := newApprovalGatedShellExec(stdin, &stdout, false)

	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	_, err := gate.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for empty (non-'y') input, got nil")
	}
}

func TestApprovalGatedShellExec_AutoYesSkipsPrompt(t *testing.T) {
	stdin := strings.NewReader("") // no input available at all
	var stdout bytes.Buffer
	gate := newApprovalGatedShellExec(stdin, &stdout, true)

	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	result, err := gate.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run with autoYes: %v", err)
	}
	if !strings.Contains(result, "hi") {
		t.Errorf("expected the command to run without any confirmation, got: %q", result)
	}
	if stdout.String() != "" {
		t.Errorf("expected no prompt to be printed with autoYes, got: %q", stdout.String())
	}
}

func TestApprovalGatedShellExec_ExposesInnerToolMetadata(t *testing.T) {
	gate := newApprovalGatedShellExec(strings.NewReader(""), &bytes.Buffer{}, true)
	if gate.Name() != "shell_exec" {
		t.Errorf("Name() = %q, want shell_exec", gate.Name())
	}
	if gate.Description() == "" {
		t.Error("expected a non-empty Description()")
	}
	if len(gate.Schema()) == 0 {
		t.Error("expected a non-empty Schema()")
	}
}
