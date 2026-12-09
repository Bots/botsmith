# botsmith - suggested commands

- Build: `go build ./cmd/botsmith` from repo root.
- Run: `go run ./cmd/botsmith`.
- If `go` is not found on this dev machine: `export PATH=$HOME/.local/go/bin:$HOME/go/bin:$PATH` (see `mem:tech_stack` for why).
- Before any push / PR / release against this repo: `gh auth switch --hostname github.com --user Bots` (this machine has a second gh-logged-in account, "wilejohnpaul", that is NOT the owner of this repo -- see `mem:core`).
- If a push to `origin` prompts for credentials or fails with a credential error after switching accounts: `gh auth setup-git`.