# Changelog

## 0.1.0

First public release.

**Setup**
- `npx lanthra init` for Next.js (App Router) and Node.js servers (Express, Fastify, Koa, NestJS,
  Hono). It shows a plan first, writes nothing without `--yes`, and `--undo` restores every file.
- `npx lanthra dev` starts the server from a per-platform binary; no Docker needed.
- `npx lanthra doctor` checks the setup, and every problem comes with its fix.
- A Docker image (`docker build -t lanthra .`) that uses the released server binary, panel inside.
- The panel's source, the design documents and the website are not part of this repository; a
  server built from source serves the API and MCP and shows a short note instead of the panel.
- Claude Code plugin with `/lanthra:setup` and `/lanthra:fix`; install instructions for other agents.

**Seeing what broke**
- Flows: what users do, built from clicks, screens, requests, data and external calls.
- Issues, one root cause each: server and browser errors, failing responses and slowness (N+1,
  slow query, slow request, slow external service, slow action). Each issue points to file:line
  through source maps.
- Plain-language titles and explanations in English and Turkish.

**Fixing with your agent**
- One-click hand-off to Claude Code, VS Code or the clipboard, with a ready prompt.
- MCP tools: `list_issues`, `get_issue`, `mark_fix_attempted`, `verify_fix` and more.
- Agent hooks tell the session about new problems and confirmed fixes.
- Verification: an issue is marked fixed only after three clean runs of the same flow.

**Production (server mode)**
- Accounts with roles, personal tokens, per-project public and secret ingest keys, and an audit log.
- Personal-data scrubbing (e-mail, national id, card, IBAN, phone, tokens), IP truncation, hashed
  user ids, and deletion of one person's data.
- Tail sampling that keeps every error and slow run, with exact counts; optional head sampling.
- `lanthra sourcemaps upload`, release tracking, backup/restore, upgrade copies, `/metrics`,
  per-project quota and a disk limit.
- Deployment guide with Caddy (automatic HTTPS).
