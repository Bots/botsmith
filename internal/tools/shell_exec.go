package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
)

// ShellExecTool runs a shell command and reports its stdout, stderr,
// and exit code back to the model as plain text. It does NOT ask for
// confirmation itself -- any approval gate (e.g. a terminal prompt
// before running) belongs in the CLI layer that calls Run, so this
// tool stays usable in non-interactive contexts too (see
// docs/mvp-plan.md M7).
type ShellExecTool struct{}

type shellExecArgs struct {
	Command string `json:"command"`
}

func (ShellExecTool) Name() string { return "shell_exec" }

func (ShellExecTool) Description() string {
	return "Run a shell command and return its stdout, stderr, and exit code."
}

func (ShellExecTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"command": {"type": "string", "description": "Shell command to run via \"sh -c\"."}
		},
		"required": ["command"]
	}`)
}

func (ShellExecTool) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	var args shellExecArgs
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("shell_exec: invalid arguments: %w", err)
	}
	if args.Command == "" {
		return "", fmt.Errorf("shell_exec: \"command\" is required")
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", args.Command)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	exitCode := 0
	if err := cmd.Run(); err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			// The command never ran at all (e.g. "sh" itself is
			// missing, or the context was cancelled) -- that is a
			// real tool error, distinct from the command running and
			// exiting non-zero.
			return "", fmt.Errorf("shell_exec: %w", err)
		}
		exitCode = exitErr.ExitCode()
	}

	return fmt.Sprintf(
		"exit code: %d\n--- stdout ---\n%s--- stderr ---\n%s",
		exitCode, stdout.String(), stderr.String(),
	), nil
}
