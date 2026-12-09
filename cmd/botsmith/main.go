// botsmith is an autonomous coding agent CLI. One-shot usage:
//
//	botsmith "read go.mod and tell me the Go version"
//	botsmith --resume 20260101_120000_ab12cd "now also run go vet"
//
// See docs/mvp-plan.md for the MVP scope and architecture.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Bots/botsmith/internal/agent"
	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/session"
	"github.com/Bots/botsmith/internal/tools"
)

const defaultSystemPrompt = "You are botsmith, an autonomous coding agent. " +
	"Use the available tools to accomplish the user's request directly " +
	"rather than just describing what you would do."

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "botsmith:", err)
		os.Exit(1)
	}
}

// run contains all of main's logic, taking args/stdin/stdout/stderr
// explicitly so tests can drive it without touching the real process
// environment or network.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "tui" {
		return runTUI(args[1:], stderr)
	}

	fs := flag.NewFlagSet("botsmith", flag.ContinueOnError)
	fs.SetOutput(stderr)
	resumeID := fs.String("resume", "", "resume an existing session by ID")
	autoYes := fs.Bool("yes", false, "run shell_exec commands without a confirmation prompt")
	model := fs.String("model", os.Getenv("BOTSMITH_MODEL"), "model name (or set BOTSMITH_MODEL)")
	if err := fs.Parse(args); err != nil {
		return err // flag package already wrote usage to stderr
	}

	prompt := strings.Join(fs.Args(), " ")
	if prompt == "" {
		fs.Usage()
		return fmt.Errorf("a prompt is required")
	}
	if *model == "" {
		return fmt.Errorf("no model specified: pass --model or set BOTSMITH_MODEL")
	}

	client, err := llm.NewClientFromEnv()
	if err != nil {
		return err
	}

	registry := tools.NewRegistry()
	for _, tl := range []tools.Tool{
		tools.ReadFileTool{},
		tools.WriteFileTool{},
		tools.EditFileTool{},
		newApprovalGatedShellExec(stdin, stdout, *autoYes),
	} {
		if err := registry.Register(tl); err != nil {
			return fmt.Errorf("register tool: %w", err)
		}
	}

	id := *resumeID
	if id == "" {
		id = session.NewID()
	}
	fmt.Fprintf(stderr, "session: %s\n", id)

	transcript, err := session.Open(id)
	if err != nil {
		return err
	}
	defer transcript.Close()

	ag := agent.New(client, registry, *model, stdout)
	ag.OnMessage = func(msg llm.ChatMessage) {
		if err := transcript.Append(msg); err != nil {
			// Surface it, but don't abort the whole run over a single
			// failed persist -- losing durability for one turn is
			// better than losing the in-flight agent loop entirely.
			fmt.Fprintf(stderr, "botsmith: warning: failed to persist a message: %v\n", err)
		}
	}

	ctx := context.Background()

	if *resumeID != "" {
		history, err := session.Load(*resumeID)
		if err != nil {
			return fmt.Errorf("resume %s: %w", *resumeID, err)
		}
		_, err = ag.Continue(ctx, history, prompt)
		return err
	}

	_, err = ag.Run(ctx, defaultSystemPrompt, prompt)
	return err
}
