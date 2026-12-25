# Changelog

## Unreleased

- The Claude Code plugin has an icon, links to its documentation and support, and a list of what it runs,
  sends and downloads.
- `/lanthra:setup` runs the exact `lanthra` version the plugin was released with, not the latest one.
- [Privacy policy](PRIVACY.md): what Lanthra records, how long it keeps it and where it goes.
- The `@lanthra/browser` README now says that it keeps a random session id in `sessionStorage`; it used to
  say it reads no storage at all.
- The example shop is now called Little Shop on every screen. Its folders and project ids keep their
  old name (`kucuk-dukkan-…`).

## 0.1.3

**Server mode: workspaces**
- Group projects into workspaces and choose who sees them, with a role per workspace (Settings →
  Workspaces). For example, a customer sees only their own app. Without a workspace nothing changes:
  everyone who signs in sees every project.
- With the first workspace, people who are not server admins see only the projects of their own
  workspaces, in the panel, the API, MCP and agent hooks. Server admins see everything. The panel says
  so before it creates the first one.
- Left out: a workspace's own admins manage its ingest keys and alerts, but only server admins create
  accounts and change who is in a workspace. There is no public sign-up.

**Server mode: alerts**
- Lanthra tells you when something new breaks, a fixed problem comes back or a fix did not work: by
  e-mail through your own mail server, or to Slack, Discord or your own web hook (signed). Slowness and
  confirmed fixes are optional. With a repeat limit and quiet hours, under Settings → Alerts.
- An alert says what broke in plain words, with links to the issue. It never contains your app's own
  error text.
- New settings: `LANTHRA_PUBLIC_URL`, `LANTHRA_SMTP_HOST`, `LANTHRA_SMTP_PORT`, `LANTHRA_SMTP_USER`,
  `LANTHRA_SMTP_PASSWORD`, `LANTHRA_SMTP_FROM` and `LANTHRA_ALERT_ALLOW_PRIVATE`.
- Left out: alerts in local mode, and sending later what quiet hours held back.

**Fixed**
- Fields in Settings no longer overlap each other.

## 0.1.2

**ASP.NET Core**
- New NuGet package, `Lanthra.AspNetCore`: `builder.AddLanthra("my-app")` replaces the block of about
  50 lines that `lanthra init` asked you to paste. It needs .NET 10 or newer, reads
  `lanthra.config.json` and the same environment variables as `@lanthra/node`, and works next to an
  OpenTelemetry exporter your app already has. Left out: Entity Framework Core queries need one more
  package, which has only preview versions, and apps on .NET 8 or 9 (out of support since November 2026) must
  move to .NET 10 first; `init` and `doctor` say so.
- `lanthra init` prints the package and the one line to add; `lanthra doctor` checks both. An app with
  the older pasted block keeps working and keeps passing.
- `lanthra init` no longer takes an app that sends OpenTelemetry to another service for one that is
  already set up.

## 0.1.1

Please update: 0.1.0 has known vulnerabilities in its server, and its server file was packaged
without run permission for Linux and macOS.

**Fixed**
- `npx lanthra dev` on Linux and macOS: the server package now marks its binary as runnable, and the
  CLI repairs a binary that is not. A server that cannot start gives a message instead of a crash.
- `server/compose.yaml` pointed at a folder without a Dockerfile; it now builds the image from the
  repository root.

**Security**
- Built with Go 1.26.12 and `golang.org/x/net` 0.64.0, which fix published vulnerabilities
  (GO-2026-7037, 7038, 7039, 7049, 7051, 7052), most of them ways to make a server use too much CPU or
  memory.

**Panel and deployment**
- The panel's source is in this repository (`ui/`); `npm run build:ui` builds it into the server.
- The panel ships its own typefaces instead of loading them from Google Fonts: opening it contacts no
  other site.
- `deploy/` has setups for server mode with automatic HTTPS: Docker with Caddy, and Dokploy, plus a
  guide for connecting apps on Vercel, Railway and other hosts. Left out: a published Docker image;
  the recipes build one from the released server.

**Documents**
- The README compares Lanthra with Sentry's local tools and lists what each example app needs.
  Its demo and screenshots show the English example shop, up to the verified fix.
- `server/README.md` is in English and describes server mode, for watching a live app on a machine
  of your own.

**Example apps**
- Screens, addresses, API paths, tables and messages are in English. Switches moved from
  `/api/anahtarlar` and `KD_ANAHTARLAR` to `/api/switches` and `KD_SWITCHES`; their names (H1, Y1, …)
  are the same. If you ran the Next.js example before, run `npm run db:reset` and copy
  `.env.example` again.
- The Next.js example's README matches the current app, and every switch says what it breaks.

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
