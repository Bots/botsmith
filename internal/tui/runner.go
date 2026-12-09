package tui

import (
	"context"
	"encoding/json"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Bots/botsmith/internal/tools"
)

// approver gates shell_exec calls through the running TUI program
// instead of blocking on stdin, which bubbletea owns while the
// program is running -- see cmd/botsmith/approval.go for the
// plain-CLI equivalent this mirrors. autoYes bypasses the prompt
// entirely, matching the CLI's --yes.
type approver struct {
	program *tea.Program
	autoYes bool
}

// decide blocks the calling goroutine (the agent loop's, never the
// bubbletea Update loop) until the chat screen answers the resulting
// approvalRequestMsg.
func (a *approver) decide(command string) bool {
	if a.autoYes {
		return true
	}
	resp := make(chan bool, 1)
	a.program.Send(approvalRequestMsg{command: command, resp: resp})
	return <-resp
}

// approvalGatedShellExec wraps tools.ShellExecTool so the TUI can
// require an in-UI confirmation before running a command. The
// underlying ShellExecTool stays usable unwrapped anywhere else.
type approvalGatedShellExec struct {
	inner tools.Tool
	ask   *approver
}

func (a approvalGatedShellExec) Name() string            { return a.inner.Name() }
func (a approvalGatedShellExec) Description() string     { return a.inner.Description() }
func (a approvalGatedShellExec) Schema() json.RawMessage { return a.inner.Schema() }

func (a approvalGatedShellExec) Run(ctx context.Context, rawArgs json.RawMessage) (string, error) {
	var args struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(rawArgs, &args) // best-effort; an empty command still shows a prompt

	if !a.ask.decide(args.Command) {
		return "", fmt.Errorf("shell_exec: user declined to run this command")
	}
	return a.inner.Run(ctx, rawArgs)
}

// streamWriter forwards every Write (one streamed content delta from
// internal/agent.Agent.Output) to the running program as a deltaMsg
// instead of writing straight to the terminal, which would corrupt
// the TUI's own rendering.
type streamWriter struct {
	program *tea.Program
}

func (w streamWriter) Write(p []byte) (int, error) {
	w.program.Send(deltaMsg(string(p)))
	return len(p), nil
}
