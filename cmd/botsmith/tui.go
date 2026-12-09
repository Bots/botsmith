package main

import (
	"flag"
	"io"
	"os"

	"github.com/Bots/botsmith/internal/agent"
	botsmithconfig "github.com/Bots/botsmith/internal/config"
	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/tui"
)

// runTUI launches the interactive TUI:
//
//	botsmith tui [--model ...] [--yes] [--resume <session-id>]
//
// Unlike the one-shot `botsmith "prompt"` mode in main.go, a missing
// API key/model here is not a hard error: resolution order is env
// vars > --model flag > a saved ~/.botsmith/config.yaml > the TUI's
// own first-run setup screen, which saves whatever the user enters
// back to that same file. See docs/mvp-plan.md M9.
func runTUI(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("botsmith tui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	resumeID := fs.String("resume", "", "jump straight into an existing session by ID")
	autoYes := fs.Bool("yes", false, "run shell_exec commands without an approval prompt")
	modelFlag := fs.String("model", "", "model name (overrides BOTSMITH_MODEL / saved config)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	apiKey := os.Getenv("BOTSMITH_API_KEY")
	baseURL := os.Getenv("BOTSMITH_BASE_URL")
	model := *modelFlag
	if model == "" {
		model = os.Getenv("BOTSMITH_MODEL")
	}

	if apiKey == "" || model == "" {
		if saved, err := botsmithconfig.Load(); err == nil && saved != nil {
			if apiKey == "" {
				apiKey = saved.APIKey
			}
			if baseURL == "" {
				baseURL = saved.BaseURL
			}
			if model == "" {
				model = saved.Model
			}
		}
	}

	var client agent.ChatCompleter
	if apiKey != "" {
		client = llm.NewClient(apiKey, baseURL)
	}

	return tui.Run(tui.Config{
		Client:         client,
		Model:          model,
		AutoYes:        *autoYes,
		ResumeID:       *resumeID,
		InitialAPIKey:  apiKey,
		InitialBaseURL: baseURL,
	})
}
