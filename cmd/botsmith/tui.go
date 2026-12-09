package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/tui"
)

// runTUI launches the interactive TUI:
//
//	botsmith tui [--model ...] [--yes] [--resume <session-id>]
//
// It is additive to the one-shot `botsmith "prompt"` mode in main.go,
// not a replacement -- see docs/mvp-plan.md M9.
func runTUI(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("botsmith tui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	resumeID := fs.String("resume", "", "jump straight into an existing session by ID, skipping the picker")
	autoYes := fs.Bool("yes", false, "run shell_exec commands without an approval prompt")
	model := fs.String("model", os.Getenv("BOTSMITH_MODEL"), "model name (or set BOTSMITH_MODEL)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *model == "" {
		return fmt.Errorf("no model specified: pass --model or set BOTSMITH_MODEL")
	}

	client, err := llm.NewClientFromEnv()
	if err != nil {
		return err
	}

	return tui.Run(tui.Config{
		Client:   client,
		Model:    *model,
		AutoYes:  *autoYes,
		ResumeID: *resumeID,
	})
}
