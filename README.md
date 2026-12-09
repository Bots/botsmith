# botsmith

An autonomous coding agent CLI, in the same category as Claude Code, Codex
CLI, and Hermes Agent. Single static binary, no runtime dependency.

Status: **MVP shipped (v0.1.0), interactive TUI added post-MVP**. One-shot
CLI, OpenAI-compatible provider, 4 tools, streaming output, resumable
sessions, and `botsmith tui` for a full-screen session picker + multi-turn
chat. See [docs/mvp-plan.md](docs/mvp-plan.md) for the build plan, current
scope, and what's deliberately not built yet.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/Bots/botsmith/main/install.sh | sh
```

Downloads the right binary for your OS/arch from the
[latest release](https://github.com/Bots/botsmith/releases) into
`~/.local/bin` (override with `BOTSMITH_INSTALL_DIR`). No sudo. Linux
and macOS only for now; Windows users grab `botsmith-windows-amd64.exe`
directly from the releases page.

## Use

```bash
export BOTSMITH_API_KEY=sk-...
export BOTSMITH_BASE_URL=https://openrouter.ai/api/v1   # or omit for api.openai.com
export BOTSMITH_MODEL=openai/gpt-4o-mini                 # any model slug that base URL serves

botsmith "read go.mod and tell me the Go version"
botsmith --yes "list the files in this directory"        # --yes skips the shell_exec confirmation
botsmith --resume <session-id-printed-to-stderr> "now also run the tests"

botsmith tui                 # interactive TUI, no env vars needed --
                              # it asks for your API key/model on first run
botsmith tui --resume <id>   # jump straight into an existing session
botsmith tui --yes           # skip the inline shell_exec approval prompt
```

The TUI is styled after Claude Code's own CLI: a plain scrolling
transcript (no boxes), a bare `> ` prompt, markdown-rendered replies,
compact one-line tool-call bullets. `/help` inside it lists slash
commands (`/new`, `/resume`, `/sessions`, `/model`, `/clear`, `/quit`);
`@partial/path` autocompletes a file reference as you type it.

## Why

Existing agent CLIs either ship as single binaries after starting
elsewhere (Codex: TS -> Rust) or never get there (Python-based tools need
a working interpreter + dependency set on the end user's machine).
botsmith is Go from day one: a true static cross-platform binary,
`curl | sh` install, fast cold start for an agent loop that spawns a lot
of short-lived tool calls.

## Design goals

- Single static binary per platform (linux/amd64, linux/arm64,
  darwin/amd64, darwin/arm64, windows/amd64). No bundled runtime.
- Boring core loop: build messages, call model, run tool calls, append
  results, repeat. Orchestration logic (planning, retries, review) lives
  in tools/skills the model invokes, not hardcoded into the loop.
- Provider-agnostic from the start (OpenAI-compatible chat completions as
  the lowest common denominator; add native providers as needed).
- Markdown+frontmatter skills, lazily loaded, as the primary extension
  mechanism. MCP as the external tool/integration protocol.
- Plain-text, greppable state: JSONL session transcripts, YAML config,
  markdown memory. Nothing in a proprietary binary format.

## Status / non-goals (for now)

No desktop app, no messaging-platform gateway, no skins. The TUI (M9)
covers the interactive-terminal-UI item that was originally deferred here;
the rest of this list is the kind of surface area that causes
identity/config drift once a project outgrows a single core team --
deliberately deferred until the CLI/TUI core is solid. See docs/mvp-plan.md
for exact scope.

## Build from source

```bash
go build -o botsmith ./cmd/botsmith
```

## License

MIT
