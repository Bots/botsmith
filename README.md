# botsmith

An autonomous coding agent CLI, in the same category as Claude Code, Codex
CLI, and Hermes Agent. Single static binary, no runtime dependency.

Status: **pre-MVP**. See [docs/mvp-plan.md](docs/mvp-plan.md) for the
build plan and current scope.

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

No desktop app, no messaging-platform gateway, no TUI, no skins. Those
are the kind of surface area that causes identity/config drift once a
project outgrows a single core team — deliberately deferred until the
CLI core is solid. See docs/mvp-plan.md for exact MVP scope.

## Build

```bash
go build ./cmd/botsmith
```

## License

MIT
