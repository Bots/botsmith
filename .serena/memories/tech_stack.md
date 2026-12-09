# botsmith - tech stack

- Go 1.27.5 (per `go.mod`'s `go` directive). No system package manager Go on this dev machine -- toolchain was installed to `~/.local/go` by hand; see `mem:suggested_commands` for the PATH fix if a shell can't find `go`.
- No external Go dependencies yet (`go.mod` has no `require` block).
- Target: single static binary per platform, no CGO, no bundled runtime. Target platforms (per README): linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64. Cross-compile via `GOOS`/`GOARCH` env vars, no separate toolchain needed per target.