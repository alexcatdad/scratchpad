---
title: Install the app
description: Install Scratchpad on a Mac with Homebrew, connect it to your server, and set up a server or a development checkout.
---

## Install the macOS app

The macOS app bundles the background capture service, its encrypted offline
queue and the `scratchpad` command for coding agents. It needs a Mac with Apple silicon running macOS 13 or
later, and a Scratchpad server you can reach. Intel and Linux app builds are not
available.

### Install and connect

```sh
brew install --cask alexcatdad/tap/scratchpad
open -a Scratchpad
```

This fully qualified install trusts only the Scratchpad cask; whole-tap trust is
not needed. See [Homebrew Tap Trust](https://docs.brew.sh/Tap-Trust).

In the app, open **Connection**, enter your server address (for example
`https://scratchpad.example.ts.net`), choose **Find Keys**, pick a key the
server accepts and choose **Connect**. Keep private keys on the computer; the
app signs with your existing SSH key or agent. From a terminal,
`scratchpad connect --server <origin>` does the same.

Start the capture service with **Start Capture Service** in the menu bar panel
or **Start** in **General**. Turn on **Start capture service at login** in
**General** to start it whenever you log in.

Then connect your coding agents: put the `scratchpad` command on your `PATH`,
install the hooks for Claude Code or Codex and add the `scratchpad-memory`
skill. See [Agent integration](/scratchpad/guides/agents/).

### Upgrades

```sh
brew upgrade --cask scratchpad
```

After an upgrade the capture service keeps running the previous version until it
restarts. The menu bar panel shows **Update installed**; choose **Restart Capture
Service** so it runs the new version. It also switches at your next login.
Installing the app does not deploy a server or transfer another computer's
configuration, signer or queued captures. See the
[distribution runbook](https://github.com/alexcatdad/scratchpad/blob/main/docs/runbooks/macos-app-distribution.md).

## Retired standalone MCP formula

The `alexcatdad/tap/scratchpad-mcp` formula is deprecated and receives no further
releases. It installed only the v0.3.0 MCP binary, without the capture service
the current tools need. Move to the app:

```sh
brew uninstall alexcatdad/tap/scratchpad-mcp
brew install --cask alexcatdad/tap/scratchpad
```

Then remove the old `scratchpad` MCP entry from each client and switch agents to
the bundled `scratchpad` command; see
[Agent integration](/scratchpad/guides/agents/#remove-an-old-mcp-entry).

## Removed AI Tools page

Earlier app versions bundled `scratchpad-mcp` and an **AI Tools** page that added
it to `~/.claude.json` or `~/.codex/config.toml`. Both are gone, so that entry
now points at a missing binary.
[Remove it](/scratchpad/guides/agents/#remove-an-old-mcp-entry) and set up the
command, hooks and skill instead.

## Run a server

The app talks to a Scratchpad server that you run yourself, on loopback or
behind HTTPS on a private network. Build and run it from a source checkout with
the steps below, or follow the
[deployment runbook](https://github.com/alexcatdad/scratchpad/blob/main/docs/runbooks/deployment.md)
for a single-host Docker installation. Remote instances need a stable HTTPS
origin set in `SCRATCHPAD_PUBLIC_URL` before you enroll passkeys. The published
`ghcr.io/alexcatdad/scratchpad:v0.3.0` image is historical and predates the Go
server; new releases are not published as container images.

## Optional GitHub-first setup

Current server source supports GitHub-first owner setup and GitHub browser sign-in; the historical v0.3.0 image predates this capability. Configure the per-instance OAuth app using the [operator runbook](https://github.com/alexcatdad/scratchpad/blob/main/docs/runbooks/github-oauth.md), then generate the same administrator setup token. Choose GitHub on the setup page and authorize your account. The token authorizes initial ownership; a GitHub username or login by itself does not. Passkey-only setup remains available. Existing owners link through authenticated Settings.

After linking, your laptop and VMs can use synchronized published SSH authentication or signing keys by proving possession. Passkeys and independent manual keys remain optional alternatives. See [Security & recovery](/scratchpad/reference/security/) and [Agent integration](/scratchpad/guides/agents/).

## Develop from source

Use Node.js **24.21.0** from `.node-version`, bun **1.4.5**, Git, OpenSSH `ssh-keygen` and Go **1.27.3**. The source backend and MCP are Go; the React dashboard is built to static files that the Go server embeds, so Node is needed to build and test, not to run. Docker Compose is an alternative for running the server.

Clone [the repository](https://github.com/alexcatdad/scratchpad) and run these commands from its root:

```sh
bun install --frozen-lockfile
export SCRATCHPAD_PUBLIC_URL=http://localhost:3000
export SCRATCHPAD_DATABASE_PATH="$PWD/data/scratchpad.sqlite"
bun run dev
```

`bun run dev` builds the dashboard, builds the Go server with it embedded and starts that one process on loopback port 3000. Open [localhost:3000](http://localhost:3000). Keep the terminal running. In a second terminal at the repository root, set the same configuration and generate the owner setup token:

```sh
export SCRATCHPAD_PUBLIC_URL=http://localhost:3000
export SCRATCHPAD_DATABASE_PATH="$PWD/data/scratchpad.sqlite"
bun run admin -- setup
```

Enter the token in the dashboard and register your first passkey. Tokens expire after 15 minutes; generating another replaces the previous token. Setup closes after owner enrollment.

Use the same database path for the administrative command and the running server. An explicit absolute path avoids creating a second database when commands run from different folders.

## Build the source checkout with Docker

```sh
docker compose up --build -d
docker compose exec scratchpad scratchpad-server setup
```

The image contains only the Go server, which serves the API and the dashboard; administrative commands call `scratchpad-server` directly. The local Compose configuration serves the dashboard on port 3000 and stores SQLite in a persistent volume. Follow the [deployment runbook](https://github.com/alexcatdad/scratchpad/blob/main/docs/runbooks/deployment.md) before moving beyond localhost: remote instances require HTTPS and a matching `SCRATCHPAD_PUBLIC_URL`.

## Recover access

A server administrator can authorize replacement-passkey registration:

```sh
bun run admin -- recover
```

For Docker:

```sh
docker compose exec scratchpad scratchpad-server recover
```

Use the dashboard recovery flow with the resulting token. Recovery preserves records and invalidates existing sessions; it does not reopen ordinary first-time setup.

## Build the CLI and capture service

```sh
cd mcp
go mod download
go build -o ../dist/scratchpad ./cmd/scratchpad
go build -o ../dist/scratchpad-service ./cmd/scratchpad-service
```

The CLI talks to a running `scratchpad-service` and never starts it; the app
normally does. These are local build instructions, not a signed release
installation.

## Verify source changes

From the repository root:

```sh
bun run lint
bun run typecheck
bun run test
bun run build
```

Also run `bun run test:backend`, `go -C backend vet ./...`, `go -C mcp test -race ./...` and `go -C mcp vet ./...`. Existing installations must follow the [Go migration procedure](https://github.com/alexcatdad/scratchpad/blob/main/docs/runbooks/go-backend-migrations.md) before switching images; schema-1 rollback requires its matching pre-upgrade snapshot and retained key.

## Work on the docs

```sh
bun run docs:dev
bun run --filter @scratchpad/docs check
bun run --filter @scratchpad/docs build
```

Open the address printed by Astro with the `/scratchpad/` base path. Static output is `apps/docs/dist`. GitHub Pages hosts this public site, not the application or your records. A successful local build does not establish a successful Pages deployment.

The app screenshots under `apps/docs/src/assets/screenshots/` are rendered from
fixture data, never captured from a screen. Regenerate them on a Mac with
`task screenshots` after a visible change to the menu bar panel or settings.
