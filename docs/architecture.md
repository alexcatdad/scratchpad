# Scratchpad architecture

Current source architecture, consolidated 20 October 2026. The [PRD](prd.md)
defines product requirements; [API contracts](api.md) and [OpenAPI](openapi.json)
define wire behavior. [Earlier architecture](archive/p0-baseline/architecture.md)
and existing [ADRs](adr/0001-github-owner-access.md) preserve prior decisions.
Published releases and installed deployments require their own version and
acceptance evidence; source support does not imply a live cutover.

## Runtime and trust boundaries

```text
Coding agent
  -> local Go `scratchpad` command (checkout discovery, provenance, mirror consent)
  -> private local Go capture service (encrypted queue, receipts, SSH sessions)
  -> HTTPS Go backend (authentication, API, persistence, workers)
       -> SQLite or PostgreSQL
       -> embedded static React dashboard (served by the same binary)
       -> optional OpenAI-compatible completion and embedding providers
```

The `backend` module is the authoritative implementation of application behavior.
The Go process owns the public origin, `/api/v1`, `/health`, `/ready`, migrations,
authentication, projects, captures, curation, audit, imports/exports and optional
AI jobs. No Node process runs in any deployment.

The dashboard (`apps/web`) is a static single-page app: plain Vite with TanStack
Router, one route at `/` whose state lives in the query string, and all data
fetched in the browser from `/api/v1` on the same origin. It has no server-side
logic. `bun run --filter @scratchpad/web build` writes static files to
`backend/internal/httpapi/dashboard/dist`, which the Go binary embeds
(`go:embed`) and serves for GET and HEAD outside `/api/`: `index.html` for `/`
only (no fallback for other paths, which are `404 NOT_FOUND`), revalidated with
`Cache-Control: no-cache`; content-hashed files under `/assets/` with
`public, max-age=31536000, immutable`; explicit content types, an `ETag`, gzip
when accepted and `X-Content-Type-Options: nosniff`. A binary built with no web
build present has no dashboard and is an API-only server. Dashboard requests
pass through the same access log as the API: method, path, status and duration,
never the query string.

`SCRATCHPAD_DASHBOARD_URL` is a development-only alternative: a loopback origin
of a running `vite dev`, to which Go proxies dashboard GET/HEAD requests after
stripping credentials and forwarding identity; cookies set by the target are
dropped. Never set it in production.

The TypeScript implementation has been removed from the current source tree.
Rollback tests extract its pinned historical revision into disposable fixtures.
Its schema-1 restriction makes it unsuitable for running against a Go-upgraded
database. Behavior-focused tests retain restored authentication, numeric import
identity and old-schema refusal. Track acceptance in the
[P0 acceptance ledger](runbooks/p0-consolidation.md).

The native macOS SwiftUI app manages collector configuration, credentials and
lifecycle. Homebrew cask updates replace the earlier in-app updater direction;
Developer ID signing, notarization and installed-upgrade acceptance remain
required. The bundled `scratchpad` command receives operation results from the
collector, never private keys or session tokens.

## Identity and authorization

One installation has one owner and multiple credentials. Independent passkeys,
administrator setup/recovery, optional GitHub OAuth and manually enrolled SSH
keys authenticate that owner. Git names and public profile snapshots are
presentation only. The [owner-access ADR](adr/0001-github-owner-access.md) governs
verified GitHub identity and synchronized published SSH keys.

Browser sessions use HttpOnly, SameSite=Strict cookies with Secure on HTTPS.
Machine sessions follow recipient-bound OpenSSH SSHSIG proof v2 and expire within
24 hours. Challenges and hashed sessions persist through restart; revocation,
credential provenance and local blocks are checked on every request. GitHub keys
require complete authentication/signing-key snapshots every five minutes and
expire 24 hours after the last complete successful refresh. Failed refreshes and
restarts never extend freshness. Independent credentials and recovery remain
available when GitHub is unavailable.

The desktop discovers local public keys and checks eligibility through the
existing SSH challenge route. Connecting proves possession and performs an
authenticated read before saving the proposed connection. The collector retains
an optional SSH-agent socket alongside public-key references; private keys remain
with the local signer. See [desktop onboarding](runbooks/desktop-ssh-onboarding.md).

The public origin must remain stable for passkeys and proof recipients. Neither
Git transport credentials nor personal access tokens substitute for Scratchpad
proof. The central server never receives client private keys. See
[authentication operations](runbooks/github-oauth.md) and the
[migration contract](runbooks/go-backend-migrations.md).

## Captures, local delivery and provenance

All eight typed captures enter the collector's private encrypted durable queue
before acknowledgment. `saved_pending` means local intake with a receipt and no
invented central ID; `delivered` retains central project/record IDs. Local intake
works offline. Work edits with an explicit project ID also have an encrypted
outbox. Project discovery and central reads require a connection.
There is no direct-server capture fallback when the collector is unavailable.

Delivery remains pinned to the original server, credential fingerprint, request
identity, client save time and per-call checkout context. Authentication must
advertise `clientSavedAt-v1` before central capture. Same identity and content
replay the original capture; changed content conflicts. Separate intentional
captures remain separate even when their text matches.

The collector writes a metadata-only diagnostic log, `service.log`, next to its
database (on macOS `~/Library/Application Support/Scratchpad/`; `--log`
overrides the path). It records service start and stop, connection-state
changes, each failed delivery attempt and each delivery, and the loss of local
storage, each failure with its concrete cause (timeout, DNS, TLS, refused
connection, HTTP status, authentication, rejection or local signing). It never
logs the server address, upstream error text, credentials or capture content.
Repeated health probes log only when the state or cause changes. The file is
private (0600) and rotates to `service.log.1` at 1 MiB.

The collector replaces credential-shaped values with a `secret://redacted/<kind>`
reference before the durable local commit, so the queue, receipts and every
delivery hold only the redacted capture. It checks the title, the confidence
reason and every string in the payload and Git context for known token and key
formats, private key blocks, credentials in URLs, values assigned to
secret-named fields and long random values. Detection is deterministic, so a
retry of the original input matches the stored capture. The receipt lists each
kind replaced and its count, never the value. This reduces risk and is not a
guarantee: a secret with no recognizable shape passes through, and source code
is not treated as secret.

Agent hook events take a separate path. The `scratchpad hook` command, called
by Claude Code and Codex hooks, maps each payload to one neutral event, keeps
only mistake signals and hands it to the collector, which redacts it, stores it
encrypted in its own bounded table and returns at once. The collector delivers
events in batches over its cached server session. Events are evidence with their
own retention and separate pending and held counts. Unbound legacy events
stay local until expiry. The server stores events only for opted-in projects.
The project activity view reads up to 50 recent events, omits prompts, inputs
and errors, and cites the events behind each repeated tool failure warning. See the accepted
clarification in [the requirements](prd.md).

Raw input, payloads, source claims, timestamps and provenance stay immutable.
Server-assigned actor identity remains distinct from descriptive attribution.
Curation creates revisions/audits; derived knowledge cites sources and never
becomes an explicit decision automatically. Unknown historical payload fields
and exact JSON numbers survive supported import/export and retrieval.

Worktrees share normalized repository project identity while retaining checkout,
branch and commit provenance. Git discovery uses trusted Git with executable
repository hooks such as filesystem monitors disabled. Non-Git and ambiguous
identities require explicit resolution. Optional repository mirrors require
saved local consent and project permission, occur after central persistence,
report failure independently and never commit or push automatically.

## Persistence and migrations

SQLite is the default: owner-private file/directory storage, WAL and bounded
connections. PostgreSQL is optional with a dedicated application database and
bounded pool. Both implement the same domain contracts. Full-text search uses
SQLite FTS5 or PostgreSQL native facilities; ordinary memory needs neither AI nor
pgvector. Export/import provides knowledge portability, not live engine migration
or credential migration.

Go recognizes historical schema 1. Ordered transactional migration 2 adds entity
ordering and migration 3 adds indexed, trigger-maintained context headers.
Migration 4 adds `agent_events`, a typed table for coding-agent hook events, and
`record_changes`, a trigger-maintained list of records in commit order. Both are
paged by a database-allocated sequence: every write is serialized, so sequence
order is commit order, which `created_at` cannot guarantee for imported records.
Migration 5 adds `work_revisions` with a project foreign key, unique revision
numbers per task and unique request IDs per project. The latest revision
defines each assignment. Older updates remain available through the history
view. Operational snapshots include work. Knowledge exports omit work.
Optional PostgreSQL passage projections have their own prerequisites. Startup
serializes migrations (`BEGIN IMMEDIATE` on SQLite and the shared transaction
advisory lock on PostgreSQL), validates installed objects and refuses malformed
or unsupported schemas without automatic repair. Migration markers and DDL commit
together. Raw captures are not rewritten.

An application role that does not own PostgreSQL tables cannot apply DDL. Run the
image's `scratchpad-server migrate` with the explicitly scoped migration role
before rollout, then serve with the ordinary application role. Readiness proves
core storage/schema availability; it does not assert provider health, indexing
coverage or complete application acceptance.

The TypeScript schema-1 executable refuses Go schemas 2/3. Rollback to that
artifact requires the verified pre-upgrade database snapshot, the retained
installation key and the old artifact. Never delete migration markers or run old
and new runtimes against the upgraded database. See
[upgrade and recovery](runbooks/go-backend-migrations.md).

## Optional AI and retrieval

Scheduled analysis tracks completed batch hashes by project scope and provider generation. Changed instructions, output schema, provider configuration or input make the affected batch eligible again. Fully rejected batches remain eligible for retry. A batch that produced accepted suggestions is checkpointed even when other suggestions were rejected. Manual analysis bypasses checkpoints. Semantic search reports incomplete index coverage, and compatible stored vectors are reused.

Database-backed leased jobs implement analysis, embeddings, private documents,
schedules, restart recovery and bounded retries without Redis. Owner settings
and per-project participation gate dispatch, persistence and retrieval. External
projects default to AI and cross-project participation disabled. Configuration
changes fence subsequent requests and discard incompatible outputs.

Provider secrets use versioned authenticated encryption with a separately retained
protected key file, `SCRATCHPAD_ENCRYPTION_KEY_FILE`. Never silently replace an
installation key. Legacy plaintext conversion is separately reportable from
schema upgrades. Missing/wrong keys block secret-dependent operations without
plaintext fallback; ordinary memory and providers needing no token remain usable.
Backups of encrypted settings require the same key. See
[secret recovery](runbooks/go-secret-configuration.md).

SQLite and PostgreSQL retain whole-record semantic search. Optional PostgreSQL
passage RAG uses operator-installed pgvector and `SCRATCHPAD_RAG_ENABLED=true`.
Durable per-record jobs index eligible history/new captures asynchronously.
Passages, source hashes, UTF-16 locations and vectors are rebuildable derivatives;
immutable captures remain authoritative. Changing completion models preserves
compatible embedding generations.

`retrieve_evidence` forwards bounded `/rag/retrieve` requests. Retrieval combines
bounded lexical and exact semantic candidates through reciprocal rank fusion,
deduplicates passages, applies live lifecycle/consent, and returns citations plus
omission and coverage information. Lexical fallback handles provider/index
unavailability. Explicit cross-project intent never overrides participation.
Scores do not establish authority. See [RAG operations](runbooks/go-rag.md) and
[compact context](runbooks/go-context.md).

## Delivery and operational ownership

Scratchpad owns its images, application manifests, workflows, migrations,
credential-file interface and upgrade/backup/restore/rollback procedures. Generic
cluster networking, storage provisioning, secret management and access policy
remain platform responsibilities. Existing databases, persistent volumes,
credentials, origins and installation keys must survive adoption.

Container publication, code merge and live production rollout are distinct.
Production migration/cutover requires reviewed operator authorization and a
verified disposable restore. Restoring a pre-upgrade snapshot loses subsequent
writes, so define the maintenance/write-admission boundary before cutover.
[Deployment procedures](runbooks/homelab-deploy.md) own the executable steps.

GitHub Actions is the canonical runner for Go race/vet/build, HTTP/MCP parity,
frontend/docs/SDK checks, PostgreSQL 18, pgvector, container restore and macOS
packaging. Local tests, canonical CI, published artifacts and deployed acceptance
are separate claims. [P0 evidence](runbooks/p0-consolidation.md) records outstanding
gates without implying acceptance from compilation alone.

## Out of scope for the single-owner architecture

The single-owner architecture excludes these capabilities.

- GitHub App user identity and repository installation integration;
- multiple users, teams, organizations and project membership;
- per-project read/write/administration authorization;
- agent credentials bound to an individual user's eligible authority;
- permission-aware search, exports, context and RAG, including derived inputs.

Existing owner OAuth and published-key synchronization do not provide these
capabilities. Future repository permissions need stable GitHub IDs, explicit
Scratchpad enforcement, bounded revalidation and revocation, transfer/removal
handling, and explicit sharing of previously personal history. No enterprise
RBAC, GitHub App migration or new RAG feature is part of P0.
