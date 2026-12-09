package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestShellExecTool_CapturesStdoutAndZeroExit(t *testing.T) {
	tool := ShellExecTool{}
	args, _ := json.Marshal(map[string]string{"command": "echo hello"})

	got, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(got, "exit code: 0") {
		t.Errorf("expected exit code 0 in output, got: %s", got)
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("expected stdout to contain 'hello', got: %s", got)
	}
}

func TestShellExecTool_NonZeroExitIsNotAGoError(t *testing.T) {
	tool := ShellExecTool{}
	args, _ := json.Marshal(map[string]string{"command": "exit 3"})

	got, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run returned a Go error for a non-zero exit, want the exit code reported in the result: %v", err)
	}
	if !strings.Contains(got, "exit code: 3") {
		t.Errorf("expected exit code 3 in output, got: %s", got)
	}
}

func TestShellExecTool_CapturesStderr(t *testing.T) {
	tool := ShellExecTool{}
	args, _ := json.Marshal(map[string]string{"command": "echo oops 1>&2"})

	got, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(got, "oops") {
		t.Errorf("expected stderr to contain 'oops', got: %s", got)
	}
}

func TestShellExecTool_MissingCommandArgErrors(t *testing.T) {
	tool := ShellExecTool{}
	args, _ := json.Marshal(map[string]string{})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("expected an error for a missing command argument, got nil")
	}
}
