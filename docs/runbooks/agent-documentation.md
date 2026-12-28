# Publish agent-readable documentation

## Scope and sources

Public documentation lives in `apps/docs/src/content/docs/`. The agent integration
guide explains local stdio setup, project scope, implemented tools, retries and
optional capabilities. Exact runtime schemas come from MCP `tools/list`; the
implemented HTTP contract is `docs/openapi.json`.

The docs build runs `apps/docs/scripts/export-agent-docs.mjs` after Astro. It
exports every plain Markdown guide without frontmatter, rewrites internal guide
links to absolute Markdown URLs where an export exists, and checks readable
counterparts and internal links against the built site. The MDX homepage is not
exported because it contains presentation components.

Generated files live only in ignored `apps/docs/dist/`:

- `llms.txt`: product introduction and linked documentation index.
- `llms-full.txt`: all Markdown guides, with agent/MCP setup first.
- `<guide-path>.md`: individual Markdown guides.

These are generated from public documentation, never from application records,
local environment files or private deployment runbooks. Do not add private URLs,
credentials or owner memory to the public source. The exports help agents read
documentation; they do not configure an MCP client or grant access to memory.

## Build and verify

Use bun 1.4.5, from the repository root:

```sh
bun run --filter @scratchpad/docs check
bun run --filter @scratchpad/docs build
bun run lint
```

The exporter fails on missing metadata, priority guides, readable counterparts or
broken internal Markdown links. Inspect `apps/docs/dist/llms.txt` and
`apps/docs/dist/guides/agents.md` for readable headings, absolute links, valid
examples and the distinction between implemented capabilities and optional AI.

The generated files are produced by the Documentation workflow; no separately
maintained copies are committed. Development mode does not run this post-build
exporter. Use a built preview to inspect text exports locally.

## Publication

On main, the Documentation workflow checks the generated site and publishes
its artifact to the dedicated `deploy` branch through the shared
[ci-actions workflow](https://github.com/alexcatdad/ci-actions#publish-a-tested-static-site-to-cloudflare).
Keep this branch reserved for generated assets. Configure Cloudflare Workers
Builds for the `scratchpad` Worker to watch only `deploy`, with previews off,
an empty build command and `npx wrangler deploy` as the deploy command.

Confirm the source SHA in the generated commit and check the matching deployment
in Cloudflare. Verify successful responses from:

- <https://scratchpad.escu.dev/llms.txt>
- <https://scratchpad.escu.dev/llms-full.txt>
- <https://scratchpad.escu.dev/guides/agents.md>
- <https://scratchpad.escu.dev/guides/agents/>

Check the live index's linked Markdown documents and compare the deployed text
with the local generated artifacts. A local build alone is not publication.

GitHub Pages serves legacy browser redirects through the shared workflow.
Use GitHub Actions as the Pages source. Check the home page and a deep link
such as <https://alexcatdad.github.io/scratchpad/guides/agents/?from=pages#setup>
for path, query and fragment preservation. Use the Cloudflare URLs directly for
plain text and Markdown clients that do not execute JavaScript.
