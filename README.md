# Lanthra

**Know what broke. Fix it with your agent. Prove it's fixed.**

You build your app with an AI agent and you do not read the code. When something breaks, Lanthra
shows you what happened in plain words, on a map of what your users actually do. It hands the
problem to your agent as a ready job. Then it checks real traffic to confirm the fix actually held.

![Lanthra finds a failing flow, explains it in plain words and prepares the job for your agent](.github/assets/demo.gif)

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

The repository has a small shop, Küçük Dükkân, with known bugs you can switch on:
[examples/kucuk-dukkan-next](examples/kucuk-dukkan-next/README.md) (Next.js + Supabase),
[examples/kucuk-dukkan-express](examples/kucuk-dukkan-express/README.md) and
[examples/kucuk-dukkan-dotnet](examples/kucuk-dukkan-dotnet/README.md).

## What you see

Every problem gets one page: what happened in plain words, where in the flow it broke, the file
and line in your code, and a ready job for your agent.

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

## Production

Run the same server in **server mode** to watch a live app. This turns on accounts, per-project
keys, an audit log, sampling that never drops errors, and source map uploads so minified errors
still point to your code. Start it with `LANTHRA_MODE=server` behind an HTTPS proxy; the settings are
listed in [server/README.md](server/README.md) (Turkish for now).

## Status

Lanthra is young (0.x). It has been tested on the example apps and on a few real projects, not yet
by many people. Expect rough edges, and please [open an issue](https://github.com/yusufhazerhan/lanthra/issues)
when something does not work: the plain-words explanation, your stack and `npx lanthra doctor`
output help most.

## Repository

| Folder | What |
| --- | --- |
| `server/` | Go server: ingest, storage, flow and issue engines, API, MCP |
| `packages/js/` | `lanthra` CLI, `@lanthra/next`, `@lanthra/node`, `@lanthra/browser`, `@lanthra/react-native` |
| `plugin/` | Claude Code plugin |
| `examples/` | Küçük Dükkân example apps with switchable, known bugs |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md) · Conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) ·
Security: [SECURITY.md](SECURITY.md) ·
Agent and coding standards: [AGENTS.md](AGENTS.md)

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
