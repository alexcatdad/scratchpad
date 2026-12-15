# Client connection documentation and acceptance

This runbook covers documenting and verifying local agent connections (Claude Code, Codex and ChatGPT desktop local chats) through the `scratchpad` command, its hooks and the companion skill. It does not authorize modifying the owner's client configuration or deploying a hosted MCP adapter.

## Authority and scope

- Agents call the `scratchpad` command bundled in the app. It hands work to the local capture service, which signs the ordinary HTTPS API requests with the owner's SSH key. The app no longer ships an MCP server.
- Hooks (`scratchpad hooks print --agent claude-code|codex`) exist only for Claude Code and Codex. They report mistake signals; they do not give the agent memory.
- Official OpenAI connection paths were checked on 2026-10-02: [MCP configuration](https://learn.chatgpt.com/docs/extend/mcp), [plugin server transport](https://developers.openai.com/plugins/build/mcp-server), and [private connectivity](https://developers.openai.com/blog/connect-private-mcp-servers-to-openai-products). ChatGPT web and hosted chats cannot reach the local command; Scratchpad has no hosted MCP endpoint.
- Verify the specific installed client UI before describing its labels as observed behavior.
- Public examples use `memory.example.com` and generic absolute paths. Keep private instance hostnames, account identifiers, credentials, and personal project history out of screenshots and public pages.

## Work handoff acceptance

Use an isolated checkout and disposable server. Confirm the project shown by
`scratchpad brief`. Create a task with `scratchpad save-work` and a unique
request ID, then inspect `scratchpad list-work -f status=open` in a second
session. Update the same ID with its current expected version and a new
request ID. Check both versions with `scratchpad list-work -F history=true`.
A stale edit must conflict. When offline, pass the explicit project ID and
verify the local receipt after reconnection before treating progress as shared.

Inspect undelivered edits with
`scratchpad list-work -f projectId=PROJECT_ID -F outbox=true`. Pending edits
retry automatically. For a rejected authentication attempt, restore the original
credential and submit the same workDraft with the original request ID. For a
version conflict, read the current revision, reconcile the draft and submit a
new request ID with the current expected version. The original conflict remains
visible until expiry.

Add `--tasks` to `scratchpad hooks print --agent codex` or
`scratchpad hooks print --agent claude-code` to include a separate
`PostToolUse` handler for native task lists. Merge the generated groups
once, preserving other tools. Review the Codex changes in `/hooks`.

The task handler matches known Git sources with agent events enabled.
It sends task titles, status and attribution to Work, independently of
activity retention. It keeps per-session links under the user configuration
directory in `Scratchpad/task-links`. Unknown repositories and disabled
projects are skipped. Project lookup needs connectivity. If a revision is
unconfirmed, inspect Work and the outbox before reconciling. Omitted
steps and deleted native tasks do not imply completion.

Activity hooks share a two-second deadline for activation and delivery. A deliberate stop
requires an explicit restart. If intake is unconfirmed, the command exits with
status 1. Check activity before replaying an event with an uncertain receipt.

The automated SQLite exercise uses disposable credentials and ports.

```sh
go -C backend test -race -count=1 -run TestAgentHookEventReachesTheServerThroughTheLocalService/sqlite .
```

Before upgrading, validate a database snapshot and retain the prior binary
and installation key. Rollback uses that snapshot with the prior runtime.
Never open schema 5 with an older runtime. Resolve pending local work first.
Do not rely on a knowledge export to restore task history.

## Read-only preparation

```sh
command -v scratchpad
scratchpad --version
scratchpad status
scratchpad hooks print --agent codex
claude mcp get scratchpad
codex mcp get scratchpad
```

If `scratchpad status` shows a connection state other than `connected`, read `service.lastError` and the service log, `service.log` next to the capture database, for the cause.

`hooks print` changes no file. `claude mcp get` health-checks the entry it shows. Inspect only the `scratchpad` entry, which from an earlier app version points at a binary that no longer exists; do not publish an unfiltered server list or configuration file, because other entries may contain private URLs or credentials. Distinguish installation from a successful authenticated tool call.

## Owner connection and verification

Use the public [agent integration guide](../../apps/docs/src/content/docs/guides/agents.md), [Codex guide](../../apps/docs/src/content/docs/guides/codex.md) or [ChatGPT macOS guide](../../apps/docs/src/content/docs/guides/chatgpt.md). The owner connects the capture service, installs hooks and the skill, and removes any old `scratchpad` MCP entry. When authorized, verify a read with an explicit checkout path or `projectId`.

A passed check needs all of:

1. The agent runs the installed `scratchpad` command.
2. An authenticated read reaches the intended instance.
3. The response resolves the intended project.

Only test capture when authorized. Use a clearly synthetic example, a fresh request ID, then retry the exact same input to verify no duplicate. Existing project history is an example dataset, not product truth.

## Screenshots

Capture the installed client's actual UI using the authorized computer-use tools, or use owner-provided screenshots. Do not generate mock setup screenshots or claim a connection works without executing a tool. If a screenshot contains personal data, capture a clean state or omit it. Do not copy private config or invoke credential prompts merely for illustration. Publish only files that actually exist, with descriptive alt text and captions naming the observed client/version/date.

## Documentation checks

```sh
bunx --bun prettier --check apps/docs/src/content/docs/guides/agents.md apps/docs/src/content/docs/guides/codex.md apps/docs/src/content/docs/guides/chatgpt.md mcp/README.md docs/runbooks/client-connections.md
bunx --bun markdownlint-cli2 apps/docs/src/content/docs/guides/agents.md apps/docs/src/content/docs/guides/codex.md apps/docs/src/content/docs/guides/chatgpt.md mcp/README.md docs/runbooks/client-connections.md
bun run --filter @scratchpad/docs check
bun run --filter @scratchpad/docs build
```

Check rendered pages at desktop and mobile widths, image paths, heading anchors, and client navigation links. A static build confirms output generation; a Pages deployment and a real client connection are separate acceptance checks.
