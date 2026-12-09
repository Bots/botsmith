# botsmith - core

- Module path: `github.com/Bots/botsmith`. Entry point: `cmd/botsmith/main.go` (placeholder only -- agent loop not yet implemented as of this writing).
- Repo: https://github.com/Bots/botsmith, owned by GitHub account "Bots" on this machine (a second account, "wilejohnpaul", is also logged in via `gh` -- always confirm active account before push/PR/release operations, see `mem:suggested_commands`).
- origin remote is HTTPS (`https://github.com/Bots/botsmith.git`), not SSH: the "Bots" account has no SSH key registered on this dev machine, only "wilejohnpaul" does. SSH push fails with "Permission denied (publickey)" even though `gh auth status` shows Bots fine. Do not switch origin to an ssh:// url without first adding a Bots SSH key.
- MVP build plan lives at `docs/mvp-plan.md` (committed, durable project doc -- not a Hermes-internal `.hermes/plans/` file).
- User's standing convention: code/doc changes land via PR, not direct push to main, even when working solo.
- See `mem:tech_stack` for language/build/version info, `mem:suggested_commands` for exact commands including the account-switch step, `mem:conventions` for code style (provisional, scaffold stage), `mem:task_completion` for the done-checklist.