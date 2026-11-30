# Scratchpad

Private, self-hosted memory for developers and coding agents. Keep decisions, findings, questions, failures, constraints, and project history—with the reasoning and provenance intact.

[Documentation](https://alexcatdad.github.io/scratchpad/) · [Product requirements](docs/prd.md) · [Architecture](docs/architecture.md) · [API](docs/api.md)

## Current source

The server is one Go binary that embeds the React dashboard as static files; nothing runs Node at runtime. Go owns authentication, persistence, migrations, HTTP APIs and optional AI/RAG. The native macOS application bundles the local Go capture service and the `scratchpad` command that coding agents call. SQLite remains the default, with optional PostgreSQL. See [P0 acceptance](docs/runbooks/p0-consolidation.md) for retirement and delivery gates; code defaults do not authorize a live production cutover.

## Published release history

Scratchpad v0.3.0 includes the TanStack Start dashboard, SQLite API, passkey enrollment, SSH-authenticated Go stdio MCP, immutable captures, deterministic search, audited metadata and relationships, source provenance, JSONL import with diagnostics, native import/export, online SQLite backups, and optional repository mirroring. It adds optional PostgreSQL, persisted AI analysis jobs, source-linked suggestions and patterns, semantic retrieval, five private Markdown formats, and dashboard/MCP controls. SQLite and the capture/retrieval workflow remain useful without AI. This release additionally includes opt-in native pgvector similarity, public GitHub profile enrichment and generated TypeScript/Go HTTP clients; see [optional extension acceptance](docs/optional-readiness.md) for verification evidence. See [release verification](https://alexcatdad.github.io/scratchpad/guides/releases/) for publication and installation evidence; the [v0.1.3 MVP](https://github.com/alexcatdad/scratchpad/releases/tag/v0.1.3) is historical acceptance evidence.

## GitHub owner access in current source

Current source adds optional GitHub browser sign-in and synchronized published SSH authentication/signing keys for the same owner across laptops and VMs. Configure one OAuth app per instance; first-owner setup still requires an administrator token. Machines prove possession locally without individual dashboard enrollment. Synchronization runs every five minutes, with a 24-hour cached-key limit during outages and persistent local blocking. Independent passkeys, manual keys and administrator recovery remain available. Published v0.3.0 artifacts predate this addition; verify the installed version before enabling it.

See the [OAuth operator runbook](docs/runbooks/github-oauth.md), [security guide](https://alexcatdad.github.io/scratchpad/reference/security/) and portable [connection skill](skills/scratchpad-connect/SKILL.md).

## Install the macOS app

Scratchpad's macOS application is the desktop installation. It bundles the
background capture service with its encrypted offline queue and the
`scratchpad` command for coding agents. It needs a Mac with Apple silicon running macOS 13 or later, and a
Scratchpad server you can reach.

Install it with Homebrew:

```sh
brew install --cask alexcatdad/tap/scratchpad
open -a Scratchpad
```

The fully qualified install grants Homebrew trust only to the Scratchpad cask.
Connect your server and SSH signer in **Connection**, or with
`scratchpad connect --server <origin>`. Upgrade with
`brew upgrade --cask scratchpad`, then choose **Restart Capture Service** when the
panel shows **Update installed**.

Coding agents use the bundled command,
`/Applications/Scratchpad.app/Contents/Helpers/scratchpad`. The cask does not
link it onto `PATH`; call it by that path or add a symlink:

```sh
ln -sf /Applications/Scratchpad.app/Contents/Helpers/scratchpad ~/.local/bin/scratchpad
scratchpad status
scratchpad tools
```

It never starts the capture service; start it from the app's menu bar panel or
turn on **Start capture service at login** in **General**. For Claude Code
and Codex, `scratchpad hooks print --agent claude-code|codex` prints hooks that
record mistake signals, and the [`scratchpad-memory` skill](skills/scratchpad-memory/SKILL.md)
teaches the agent to call the command. See the
[installation guide](https://alexcatdad.github.io/scratchpad/guides/installation/),
[agent integration](https://alexcatdad.github.io/scratchpad/guides/agents/) and
the [app distribution runbook](docs/runbooks/macos-app-distribution.md).

The app no longer bundles `scratchpad-mcp` or the **AI Tools** page that
registered it. Remove any `scratchpad` MCP entry it added
(`claude mcp remove scratchpad`, `codex mcp remove scratchpad`).

The standalone `alexcatdad/tap/scratchpad-mcp` formula is deprecated: it
distributes v0.3.0, which predates the app, the capture service and the current
authentication contract. Uninstall it and switch to the app.

## Run with Docker

The historical v0.3.0 image supports Linux ARM64 and AMD64. It predates the Go server; for current source, build locally with `docker compose up --build -d` (below):

```sh
docker volume create scratchpad-data
docker run -d --name scratchpad --restart unless-stopped \
  -p 127.0.0.1:3000:3000 \
  -e SCRATCHPAD_PUBLIC_URL=http://localhost:3000 \
  -v scratchpad-data:/data \
  ghcr.io/alexcatdad/scratchpad:v0.3.0
docker exec scratchpad npm run admin -- setup
```

That is the released v0.3.0 command, which retains its historical TypeScript
implementation. An image built from current source contains only the Go binary:
run `docker exec scratchpad scratchpad-server setup` (or `recover`,
`backup /data/<file>`, `migrate`) instead. In a source checkout,
`bun run admin -- <command>` runs the same Go CLI. Before upgrading existing
volumes, follow the [Go migration and rollback procedure](docs/runbooks/go-backend-migrations.md).

Open `http://localhost:3000`, enter the single-use setup token, and register a passkey. The named `scratchpad-data` volume stores the database. Additional passkeys and independent SSH public keys are enrolled in **Settings**. Never send a private key to the server.

For a remote deployment, use your exact HTTPS origin and a TLS reverse proxy; keep the application port private. The [installation guide](https://alexcatdad.github.io/scratchpad/guides/installation/) includes a Compose configuration. The [deployment runbook](docs/runbooks/deployment.md) covers persistent-volume backup/restore, upgrades, and rollback.

Lost-credential recovery is an explicit administrator action:

```sh
docker exec scratchpad npm run admin -- recover          # v0.3.0 image
docker exec scratchpad scratchpad-server recover         # current source image
```

For a source checkout, the repository's `docker compose up --build -d` builds the current source instead of pulling the release image.

## Develop

Use the Node 24 version in `.node-version`, bun 1.4.5, Go 1.27.3, Git and OpenSSH.

```sh
bun install --frozen-lockfile
export SCRATCHPAD_PUBLIC_URL=http://localhost:3000
export SCRATCHPAD_DATABASE_PATH="$PWD/data/scratchpad.sqlite"
bun run dev
```

Development builds the dashboard to static files, builds the Go server with them embedded and starts that one binary on loopback port 3000. For hot reloading, run `bun run --filter @scratchpad/web dev` (Vite on `127.0.0.1:4000`) and start the server with `SCRATCHPAD_DASHBOARD_URL=http://127.0.0.1:4000 bun run dev`; that variable is development-only. Keep private runtime state outside served workspaces.

In another terminal, use the same absolute database path and public URL for the server and administrator command (see `.env.example`):

```sh
export SCRATCHPAD_PUBLIC_URL=http://localhost:3000
export SCRATCHPAD_DATABASE_PATH="$PWD/data/scratchpad.sqlite"
bun run admin -- setup
```

Build the CLI and capture service:

```sh
cd mcp
go build -o ../dist/scratchpad ./cmd/scratchpad
go build -o ../dist/scratchpad-service ./cmd/scratchpad-service
```

See [CLI and tools](mcp/README.md) and the [development runbook](docs/runbooks/development.md).

## Inspect and maintain memory

Open a record to inspect its original payload, capture provenance, evidence, relationship chain, metadata revisions, and audit events. Corrections update curated metadata; original captures remain unchanged. Project settings control allowed capture types, mirror eligibility, and cross-project analysis permission.

**Settings → Import a decision log** accepts a JSONL file and destination project. Inspect its import notes: malformed or incomplete source entries remain visible as diagnostics, and historical authority is not silently promoted to verified fact. Native exports move knowledge and audit history between instances; use the administrator SQLite backup for operational recovery including authentication state.

## Release verification

Releases are built, signed, notarized and published by an explicit local task on the owner's Mac using [release-tools](docs/runbooks/release.md); no CI workflow builds, signs or publishes. A release publishes the signed and stapled `Scratchpad.app` archive with `SHA256SUMS` and a manifest to GitHub, and updates the Homebrew cask. Apple signing and notarization credentials stay in the local macOS Keychain.

See the [remaining-product acceptance ledger](docs/post-mvp-readiness.md) for the current source and the [MVP readiness evidence](docs/runbooks/mvp-readiness.md) for prior installation checks. Publication, installation on a particular platform, and acceptance in your deployment remain distinct outcomes.

## Quality gates

```sh
bun run lint
bun run build
bun run typecheck
bun run test
bunx playwright install chromium
bun run test:e2e
```

Run `bun run test:backend` and `go -C backend vet ./...` for the Go API. From `mcp/`, also run `go vet ./...` and `go test -race ./...`. The browser integration test uses disposable SQLite storage and a virtual passkey, then drives the real Go tools through capture and server restart. No production authentication bypass is provided.

`task check` runs the full local gate. GitHub Pages hosts only the public static documentation, never the private application or its records.

## Principles

- Useful without AI, PostgreSQL, or an external identity provider.
- One owner, multiple credentials; private keys stay local.
- Original captures remain immutable; curated changes are audited.
- Central storage is authoritative. Optional mirrors never commit or push Git.
- Typed capture stays lightweight and evolves through actual usage.
