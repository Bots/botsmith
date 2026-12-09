# botsmith - conventions

- Provisional -- codebase is a placeholder scaffold as of this writing, no real packages landed yet. Revisit once the MVP plan (`docs/mvp-plan.md`) lands actual code.
- Standard `gofmt`/`go vet` formatting, no deviations established yet.
- Code and doc changes land via a feature branch + PR, merged after review, never a direct push to `main` -- applies even when the acting agent is working solo on this repo (user's cross-project standing convention, see `mem:core`).