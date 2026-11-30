# Contributing

Thanks for helping. Read [AGENTS.md](AGENTS.md) first: it holds the project's
invariants, layout and checks, for people and agents alike.

## Setup

```sh
brew install go go-task node@24 oven-sh/bun/bun
bun install --frozen-lockfile
task check
```

Swift checks need Xcode for macOS 26. PostgreSQL, pgvector, browser and
container acceptance need extra services; see
[the development runbook](docs/runbooks/development.md).

Go backend work also runs in the devcontainer / GitHub Codespaces (Linux; no Swift).

## Changes

- Branch from `main` and open a pull request back to `main` on GitHub.
- Use Conventional Commit messages (`feat:`, `fix:`, `docs:`, `test:`, `ci:`, `chore:`).
- Run `task check` before pushing; add tests for new behaviour.
- Use synthetic fixtures, never real credentials or personal data.
- Describe the observable problem, the change, and the checks you ran.

Pull requests get one server-side check, `homelab/build` (the homelab's
git-hook build and deploy), which does not run the tests; run `task check`
locally before pushing. Pull requests are squash-merged.

## Releases

Maintainers release locally with release-tools; see the Release section of
AGENTS.md. Contributors never need signing credentials.
