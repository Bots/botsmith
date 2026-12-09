# botsmith MVP Plan

> Durable project doc, not a Hermes execution plan. Lives in this repo for
> as long as the project does; update it as scope changes instead of
> leaving it stale.

## Goal

Ship a single Go binary that runs an autonomous coding-agent loop in a
terminal: reads a user prompt, calls an LLM with tool-calling, executes a
small set of tools (shell, file read/write/edit), and iterates until the
model stops requesting tools. No desktop app, no gateway, no skills
system yet — those come after the core loop is proven.

## Architecture

```
cmd/botsmith/        CLI entrypoint (flag parsing, config load, run loop)
internal/agent/       core loop: build messages -> call model -> run tools -> repeat
internal/llm/         provider client(s), starting with one OpenAI-compatible client
internal/tools/       tool implementations + the schema each exposes to the model
internal/session/     JSONL transcript read/write, session resume
internal/config/      config.yaml load/validate (XDG-ish ~/.botsmith/config.yaml)
```

Core loop is intentionally dumb: it does NOT contain planning, retries,
or review logic. All of that belongs in the model's own tool use, later
in skills. The loop's only job is message bookkeeping and tool dispatch.

## Tech stack

- Go (toolchain pinned in go.mod, currently 1.27.5).
- stdlib `net/http` for the model API client — no HTTP framework needed
  for a CLI making outbound calls only.
- stdlib `encoding/json` for the OpenAI-compatible chat completions
  wire format (tool calls, streaming deltas).
- No ORM/DB: session transcripts are JSONL files on disk.

## MVP scope (in)

1. One provider: OpenAI-compatible chat completions endpoint (works
   against OpenAI, OpenRouter, and most local servers like llama.cpp
   `--api-server`/vLLM without a second code path). API key from env var
   `BOTSMITH_API_KEY`, base URL from `BOTSMITH_BASE_URL`.
2. Four tools: `shell_exec` (run a command, return stdout/stderr/exit
   code), `read_file`, `write_file`, `edit_file` (literal find/replace,
   fail loud on ambiguous or missing match — no fuzzy matching yet).
3. Streaming output to the terminal as the model generates (not just
   tool-call JSON dumped at the end).
4. Session transcript: every turn appended to
   `~/.botsmith/sessions/<id>.jsonl` as it happens (crash-safe: a killed
   process loses at most the in-flight turn, not the whole session).
5. `botsmith "prompt"` one-shot mode and `botsmith --resume <id>` to
   continue a transcript.
6. A conservative approval gate: any `shell_exec` call prints the exact
   command and requires a terminal confirmation before running, unless
   `--yes` is passed. (No fine-grained allow/deny lists yet — that's
   post-MVP.)

## MVP scope (out — explicitly deferred)

- Multiple providers / provider auto-detection.
- Skills, memory, MCP client support.
- Subagent delegation, cron, background jobs.
- Desktop app, messaging gateway.
- Fuzzy-match file editing (literal exact-match only for MVP).
- Config beyond the two env vars above.

Cutting this list short on purpose: the goal is a working loop a real
user can point at a real repo and get real value from, not a feature
checklist. Every item above is a separate, well-scoped follow-up once
the loop itself is proven useful.

## Milestones

### M0 — scaffold (done)
- [x] go.mod, cmd/botsmith placeholder, README, LICENSE, repo pushed.
- [x] Serena activated, baseline memories written.

### M1 — static types and wire format (done)
- Files: `internal/llm/types.go`
- Define the request/response structs for OpenAI-compatible chat
  completions: `ChatMessage{Role, Content, ToolCalls}`,
  `ToolCall{ID, Name, Arguments}`, `ChatRequest`, `ChatResponse`.
- Validation: `go build ./...` passes; a table test round-trips a sample
  JSON payload (from OpenAI's own docs) through `json.Unmarshal` into
  these structs without data loss.

### M2 — non-streaming client (done)
- Files: `internal/llm/client.go`, `internal/llm/client_test.go`
- `Client.Complete(ctx, ChatRequest) (ChatResponse, error)` — one HTTP
  POST, reads `BOTSMITH_API_KEY`/`BOTSMITH_BASE_URL`.
- Test against an `httptest.Server` stub returning a canned response —
  no real network call in unit tests.
- Validation: `go test ./internal/llm/...` passes.

### M3 — tool registry + two tools (done)
- Files: `internal/tools/registry.go`, `internal/tools/read_file.go`,
  `internal/tools/write_file.go`
- A `Tool` interface: `Name() string`, `Schema() json.RawMessage`,
  `Run(ctx, args json.RawMessage) (string, error)`.
- Registry maps tool name -> implementation, and renders the schema
  list the model needs for the `tools` field of a chat request.
- Validation: unit test calls `read_file` and `write_file` against a
  temp dir and checks round-trip content.

### M4 — shell_exec + edit_file tools (done)
- Files: `internal/tools/shell_exec.go`, `internal/tools/edit_file.go`
- `shell_exec`: runs via `os/exec`, captures stdout/stderr separately,
  returns exit code; the approval gate (confirm or `--yes`) lives in the
  CLI layer that calls this tool, not inside the tool itself.
- `edit_file`: literal `strings.Count` to require an exact, unique
  match before replacing; returns a clear error naming the ambiguity if
  count != 1.
- Validation: unit tests for both; `edit_file` has a case proving it
  refuses an ambiguous 2-occurrence match.

### M5 — the agent loop (done)
- Files: `internal/agent/loop.go`
- `Run(ctx, systemPrompt, userPrompt string) error`: builds the message
  list, calls `llm.Client.Complete`, if the response has tool calls,
  dispatches each through the tool registry and appends results as
  `tool` role messages, loops; otherwise prints the model's final text
  and returns.
- Validation: integration test with a fake `llm.Client` (interface, not
  concrete struct) that scripts a fixed sequence of responses (one tool
  call then a final answer) and asserts the loop terminates with the
  right output and exactly the expected tool was invoked.

### M6 — session transcript (done)
- Files: `internal/session/transcript.go`
- Append-only JSONL writer, one line per message, flushed (not just
  buffered) after every write.
- `Load(id string) ([]Message, error)` to support `--resume`.
- Validation: write N messages, kill the process (simulate via not
  calling a close/flush step the code doesn't need), reopen, confirm all
  N lines are present and parse.

### M7 — CLI wiring (done)
- Files: `cmd/botsmith/main.go` (replaces the placeholder)
- Flag parsing (`flag` stdlib is enough for MVP: positional prompt,
  `--resume`, `--yes`).
- Streaming: switch the M2 client to support SSE streaming deltas, print
  tokens as they arrive.
- Validation: manual run against a real provider (OpenRouter free tier
  or local llama.cpp server) doing a real two-tool-call task (e.g. "read
  go.mod and tell me the Go version") end to end. **Done**: ran against
  OpenRouter (`openai/gpt-4o-mini`), prompt "read go.mod and tell me the
  Go version" -> model called `read_file`, got back `go 1.27.5`, answered
  correctly. Transcript verified on disk with the full 5-message
  sequence (system/user/assistant+tool_call/tool/assistant).

### M8 — install script + first release (done)
- Files: `install.sh`, `.github/workflows/release.yml`
- `install.sh`: detect OS/arch, download the matching binary from the
  latest GitHub release, drop it in `$HOME/.local/bin` (or `$PATH`
  equivalent), no sudo.
- GitHub Actions: on tag push, cross-compile for the five target
  platforms (see README) with `GOOS`/`GOARCH`, attach binaries to a
  GitHub Release via `gh release create`.
- Validation: tag `v0.1.0`, confirm the workflow run succeeds and
  produces 5 downloadable binaries; run `install.sh` against the
  released tag from a clean shell and confirm `botsmith` ends up on
  `PATH` and runs. **Done, with a caveat**: the GitHub Actions job
  could not run -- the `Bots` account is billing-locked on Actions
  (`gh run view` annotation: "account is locked due to a billing
  issue"), unrelated to the workflow itself. Worked around it for this
  release by building the same 5 binaries locally and uploading them
  directly with `gh release create`. `install.sh` was then verified end
  to end against the real, live release from a fully clean environment
  (`env -i`, fresh `$HOME`, minimal `$PATH`) and it downloaded, chmod'd,
  and ran the binary correctly. The workflow file itself is unverified
  by an actual Actions run -- re-tag or re-run once billing is fixed to
  get a real CI-built release.

## Definition of done for the MVP

- [x] `go build ./...` and `go vet ./...` clean.
- [x] `go test ./...` passes (unit tests from M1-M6).
- [x] M7's manual end-to-end run actually completes a real multi-tool
      task against a real provider, with streamed output.
- [x] `v0.1.0` tagged, GitHub Release has 5 platform binaries attached.
- [x] `install.sh` verified from a clean shell (no existing `~/.botsmith`
      or cached binary).
- [x] README's Build section still matches the actual build command.

## Post-MVP

### M9 — interactive TUI (done, redesigned after first-pass review)
- Files: `internal/tui/` (model, styles, runner, mentions, markdown,
  messages), `internal/config/` (+ test), `cmd/botsmith/tui.go`,
  `internal/session/list.go` (+ test).
- `botsmith tui [--model] [--yes] [--resume <id>]`: a bubbletea
  (github.com/charmbracelet/bubbletea + lipgloss + glamour; bubbles for
  textarea/textinput/viewport/spinner) full-screen app styled after
  Claude Code's own CLI look (plain scrolling transcript, no
  boxes/borders, a bare `> ` prompt) in red instead of its usual accent
  color. The first pass of this milestone used a bordered-card look
  with a separate full-screen session-picker list; both were reworked
  after review in favor of this plainer, Claude-Code-like design and
  slash commands.
- Features:
  - First-run setup screen: if no API key/model is resolved from env
    vars or a saved `~/.botsmith/config.yaml`, the TUI asks for API
    key / base URL / model (tab between fields, enter on the last one
    saves and continues) instead of hard-failing like the one-shot
    CLI does. `internal/config` persists it (0600, since it holds a
    key) so this is a one-time cost. See `cmd/botsmith/tui.go`'s
    resolution order: env > `--model` flag > saved config > setup
    screen.
  - No separate picker screen: slash commands replace it --
    `/new`, `/resume [id]` (no id: lists sessions), `/sessions`,
    `/model [name]`, `/clear`, `/help`, `/quit`/`/exit`.
  - Live token streaming, markdown-rendered assistant replies
    (`internal/tui/markdown.go`, glamour with a red stylesheet;
    streaming shows raw text with a trailing cursor block, then swaps
    to the rendered version once the message is final -- partial
    markdown mid-stream renders badly, so it isn't attempted),
    one-line tool-call bullets (`⏺ name(args)`) and collapsed,
    indented tool-result lines (`⎿ ...`, `+N more lines`), an inline
    `[y/n]` approval prompt for `shell_exec` instead of a modal dialog
    (bubbletea owns stdin while running, so `cmd/botsmith/approval.go`'s
    stdin-prompt approach doesn't apply here -- see
    `internal/tui/runner.go`'s `approver`). `--yes` bypasses it, same
    semantics as the one-shot CLI's `--yes`.
  - `@`-mention file-path autocomplete in the input (tail-of-input
    only -- completes an `@query` at the END of what's typed so far;
    not mid-line insertion, since bubbles' textarea doesn't expose a
    clean byte-offset cursor API to make that safe -- documented
    scope cut in `internal/tui/mentions.go`). Tab/enter accepts the
    highlighted match, up/down moves the selection.
  - Multi-turn: the chat screen keeps looping (`agent.Continue`)
    across however many prompts the user sends in one sitting.
- The agent loop itself (`internal/agent`) needed no changes: its
  existing `Output io.Writer` (streamed deltas) and `OnMessage
  func(llm.ChatMessage)` (every appended message) hooks were exactly
  what the TUI needed to drive a live view -- see
  `internal/tui/runner.go`'s `streamWriter` and
  `internal/tui/model.go`'s `buildAgent`.
- Validation: `go build ./...`, `go vet ./...`, `go test ./...` all
  clean (both on the dev machine, linux/amd64, and linux/arm64 on a
  Raspberry Pi for the first pass). Manually exercised end to end over
  a real pty session after the redesign: first-run setup screen
  renders and accepts tabbed input, saves `~/.botsmith/config.yaml`
  (verified on disk, 0600), transitions into chat; `/help` and
  `/model` (no-arg) render correctly; typing `@READM` then enter
  showed the autocomplete popup and completed it to `@README.md`
  (confirmed this is accept-the-suggestion, not send -- sending
  requires a second enter once no suggestion is active); the actual
  send then made a real HTTP call to the configured provider, got a
  real 401 (fake key), and rendered it plainly (no box) below the
  transcript, with the status line returning to "ready". Not yet
  exercised: a real successful model reply (so markdown rendering and
  a true `shell_exec` approval round-trip are unverified beyond code
  review) -- no funded API key was available during this session;
  worth a follow-up manual run once there is one.
- Risk carried forward: `github.com/charmbracelet/bubbles`, `lipgloss`,
  and `glamour` are all from the same charm.sh ecosystem; `bubbles`
  and `lipgloss` v1 are flagged deprecated upstream in favor of
  v2/`charm.land` successors. v1 is what's vendored here (stable,
  widely used); revisit if v1 stops receiving fixes.

## Risks / open questions

- **Provider surface**: starting with OpenAI-compatible chat completions
  only (no native Anthropic/Gemini format) is a real scope cut — some
  providers' tool-calling behavior differs subtly (parallel tool calls,
  streaming tool-call deltas). Revisit once M7 is working against one
  real provider; don't try to abstract this before there's a second
  provider to abstract against.
- **Approval gate UX**: a confirm-per-shell-call prompt is safe but
  will feel heavy for a multi-step task. Post-MVP: a session-scoped
  allowlist (approve a command pattern once, don't re-ask). Not in MVP
  scope — don't build it early.
- **No tests exist for the scaffold itself** (M0) — nothing to test yet,
  expected at this stage.
- **Naming collision risk**: "botsmith" was not checked against
  existing PyPI/npm/crates.io/Go-proxy package names before this plan
  was written. Check before the first public release announcement.
- **GitHub Actions is billing-locked on the `Bots` account** as of
  v0.1.0: `.github/workflows/release.yml` cannot run (`gh run view`
  reports "account is locked due to a billing issue"), so v0.1.0's
  release binaries were built locally and uploaded by hand with `gh
  release create` instead of by CI. The workflow file itself has only
  been verified by running its exact build matrix locally, never by an
  actual Actions run. Fix the account's billing before the next tag, or
  releases will keep needing this manual workaround indefinitely.
