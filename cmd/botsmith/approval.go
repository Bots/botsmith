package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Bots/botsmith/internal/tools"
)

// approvalGatedShellExec wraps tools.ShellExecTool so the CLI layer can
// require a terminal confirmation before running a command, per
// docs/mvp-plan.md's "the approval gate ... lives in the CLI layer that
// calls this tool, not inside the tool itself." The underlying
// ShellExecTool stays usable unwrapped in any non-interactive context.
type approvalGatedShellExec struct {
	inner   tools.Tool
	reader  *bufio.Reader
	writer  io.Writer
	autoYes bool
}

func newApprovalGatedShellExec(stdin io.Reader, stdout io.Writer, autoYes bool) approvalGatedShellExec {
	return approvalGatedShellExec{
		inner:   tools.ShellExecTool{},
		reader:  bufio.NewReader(stdin),
		writer:  stdout,
		autoYes: autoYes,
	}
}

func (a approvalGatedShellExec) Name() string            { return a.inner.Name() }
func (a approvalGatedShellExec) Description() string     { return a.inner.Description() }
func (a approvalGatedShellExec) Schema() json.RawMessage { return a.inner.Schema() }

func (a approvalGatedShellExec) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	if !a.autoYes {
		var args struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(rawArgs, &args) // best-effort; an empty command still shows a prompt

		fmt.Fprintf(a.writer, "\nshell_exec wants to run:\n  %s\nAllow? [y/N] ", args.Command)
		line, err := a.reader.ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("shell_exec: failed to read confirmation: %w", err)
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != "y" && answer != "yes" {
			return "", fmt.Errorf("shell_exec: user declined to run this command")
		}
	}

	return a.inner.Run(ctx, rawArgs)
}
