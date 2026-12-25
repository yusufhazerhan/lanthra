# Lanthra

**Know what broke. Fix it with your agent. Prove it's fixed.**

You build your app with an AI agent and you do not read the code. When something breaks, Lanthra
shows you what happened in plain words, on a map of what your users actually do. It hands the
problem to your agent as a ready job. Then it checks real traffic to confirm the fix actually held.

![Lanthra finds a failing flow, explains it in plain words, prepares the job for your agent and confirms the fix](.github/assets/demo.gif)

- **Plain words, not stack traces.** You see "The checkout broke: the payment service did not
  answer". Your agent sees the file and line.
- **One click to your agent.** The issue goes to Claude Code (or Codex, Cursor) with everything it
  needs: what the user did, which step broke, where in the code, and what "done" means.
- **Verified from real use.** After the fix, Lanthra watches the same flow run cleanly three
  times before it marks the issue fixed. If the problem comes back, the issue reopens.
- **Slowness too.** Repeated queries (N+1), slow queries, slow services and slow screens become
  issues in the same loop.
- **Local and private.** It runs on your machine, needs no account, and sends nothing anywhere you
  did not configure. Personal data (e-mails, card numbers, tokens) is scrubbed before storage.

## Install

Tell your agent:

> Install Lanthra in this project

That is all. With the Claude Code plugin it runs `/lanthra:setup`, and any other agent can follow
[the install instructions](INSTALL.md). Behind the scenes it runs:

```
npx lanthra init          # shows every change first; nothing is written yet
npx lanthra init --yes    # adds two small hooks to your app and the agent tools
npx lanthra dev           # starts Lanthra at http://localhost:4400
npx lanthra doctor        # checks everything and says how to fix what is not right
```

`npx lanthra init --undo` puts every file back exactly as it was.

**Supported:** Next.js (App Router, Supabase shows up as data steps), Node.js servers (Express,
Fastify, Koa, NestJS, Hono), ASP.NET Core and Expo / React Native apps. Windows, macOS and Linux;
no Docker needed.

### Claude Code plugin

```
/plugin marketplace add yusufhazerhan/lanthra
/plugin install lanthra@lanthra
```

`/lanthra:setup` installs Lanthra in the current project. `/lanthra:fix` takes the open
problems one by one, fixes them and waits for Lanthra to confirm.

### With Docker

If you prefer a container to `npx lanthra dev`, build the image from this repository. It uses the
released server binary, panel included:

```
docker build -t lanthra .
docker run -d --name lanthra -p 127.0.0.1:4400:4400 -p 127.0.0.1:4318:4318 -v lanthra-data:/data lanthra
```

Then run `npx lanthra init --yes` in your app as above; the panel is at http://localhost:4400.
The container cannot read your app's build folder, so errors point to file and line only after
`npx lanthra sourcemaps upload`. `npx lanthra dev` runs on your machine and reads them directly, so it
is the easier path.

### Try it without your own app

The repository has a small shop, Küçük Dükkân (Turkish for "little shop"), with known bugs you can
switch on:

| Example | You need |
| --- | --- |
| [ASP.NET Core](examples/kucuk-dukkan-dotnet/README.md) | The .NET SDK; no Docker, no database server |
| [Next.js + Supabase](examples/kucuk-dukkan-next/README.md) | Node.js and Docker |
| [Express + Postgres](examples/kucuk-dukkan-express/README.md) | Node.js and Docker (it uses the same Supabase database) |

## What you see

Every problem gets one page: what happened in plain words, where in the flow it broke, the file
and line in your code, and a ready job for your agent. The panel is in
English or Turkish.

![An issue in the Lanthra panel](.github/assets/issue.png)

Flows show what your users actually do, step by step, and which runs failed.

![Flows in the Lanthra panel](.github/assets/flows.png)

## How it works

```
your app ──(OpenTelemetry + a small browser script)──▶ Lanthra (one binary, SQLite)
                                                          │  flows, issues, plain words
                                         panel ◀──────────┤
                              your agent (MCP) ◀──────────┘  get_issue, mark_fix_attempted, verify_fix
```

- `@lanthra/next` / `@lanthra/node` record requests, database calls and errors with OpenTelemetry.
- `@lanthra/browser` records clicks, screens and browser errors, and links them to the server work
  they caused.
- The server turns traces into **flows** (what users do) and **issues** (one root cause each). It
  explains them in plain language and serves the agent through MCP and hooks.

## How it differs from Sentry's tools

If you read stack traces comfortably, or your team already uses Sentry, its tools may suit you better:

- [`sentry local`](https://cli.sentry.dev/migrating-from-spotlight/) (the successor of Spotlight)
  shows errors, traces and logs from Sentry SDKs on your own machine while you develop.
- [Sentry's MCP server](https://github.com/getsentry/sentry-mcp) connects your agent to the
  issues in a hosted or self-hosted Sentry.

Lanthra is for people who build with an agent and do not read the code. It starts from what the user
was doing, not from the exception, and explains the problem in plain words. An issue is marked fixed by
three clean runs of the same flow, not by someone saying it is done. It is also much younger and
supports far fewer stacks.

## Production: not only on your machine

Run the same server in **server mode**, on a machine of your own, to watch a live app. This turns on
accounts, per-project keys, an audit log, sampling that never drops errors, and source map uploads so
minified errors still point to your code. It can alert you by e-mail, Slack, Discord or a web hook when
something breaks, and workspaces decide who sees which project.

[deploy/](deploy/README.md) has ready setups with automatic HTTPS: Docker with Caddy, or Dokploy. It
also shows how to connect an app on Vercel, Railway or any other host. All settings are in
[server/README.md](server/README.md).

## Status

Lanthra is young (0.x). It has been tested on the example apps and on a few real projects, not yet
by many people. Expect rough edges, and please [open an issue](https://github.com/yusufhazerhan/lanthra/issues)
when something does not work: the plain-words explanation, your stack and `npx lanthra doctor`
output help most.

## What is open source

Everything you run: the server, the panel, the packages, the CLI, the Claude Code plugin, the deploy
recipes and the examples are in this repository under Apache-2.0.

## Repository

| Folder | What |
| --- | --- |
| `server/` | Go server: ingest, storage, flow and issue engines, API, MCP |
| `packages/dotnet/` | `Lanthra.AspNetCore`, the NuGet package for ASP.NET Core |
| `packages/js/` | `lanthra` CLI, `@lanthra/next`, `@lanthra/node`, `@lanthra/browser`, `@lanthra/react-native` |
| `ui/` | The panel (SvelteKit), embedded in the server |
| `deploy/` | Server mode with automatic HTTPS (Docker + Caddy, or Dokploy) |
| `plugin/` | Claude Code plugin |
| `examples/` | Küçük Dükkân example apps with switchable, known bugs |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md) · Conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) ·
Security: [SECURITY.md](SECURITY.md) · Privacy: [PRIVACY.md](PRIVACY.md) ·
Agent and coding standards: [AGENTS.md](AGENTS.md)

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
