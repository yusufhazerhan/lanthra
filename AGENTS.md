# AGENTS.md

Instructions for coding agents (Claude Code, Codex, Cursor) and people working in this repository.
This file is the single source of truth for how work is done here. `CLAUDE.md` imports it.
When a rule here and your habit disagree, this file wins.

## What Lanthra is

A local-first tool for people who build apps with AI agents and do not read the code. It records
what happens when the app is used (clicks, screens, requests, database calls, errors), shows what
broke in plain words, sends the fix to the user's agent as a ready job, and verifies the fix from
real traffic. Server: Go. Packages: TypeScript. Panel: SvelteKit (static, embedded in the server).

## Repository map

| Path | What lives there |
| --- | --- |
| `server/` | Go server: OTLP ingest, SQLite store, flow and issue engines, REST API, MCP, auth, embedded panel |
| `server/internal/<pkg>` | One concern per package (`ingest`, `normalize`, `scrub`, `store`, `flows`, `issues`, `plain`, `prompt`, `auth`, `workspaces`, `alerts`, `api`, `mcp`, `web`) |
| `packages/js/browser` | `@lanthra/browser`: clicks, screens, fetch, errors, traceparent |
| `packages/js/next` | `@lanthra/next`: OpenTelemetry setup for Next.js + `<LanthraBrowser />` |
| `packages/js/node` | `@lanthra/node`: plain Node.js servers (Express) |
| `packages/js/cli` | `lanthra` command: `init`, `doctor`, `dev`, `hook`, `sourcemaps` |
| `packages/dotnet` | `Lanthra.AspNetCore` (NuGet): `builder.AddLanthra()` for ASP.NET Core, and its tests |
| `ui/` | Panel (SvelteKit 3, Svelte 5 runes, static adapter) |
| `deploy/` | Recipes for running server mode: Docker with Caddy, Dokploy |
| `plugin/` | Claude Code plugin (`/lanthra:setup`, `/lanthra:fix`) |
| `examples/` | Küçük Dükkân example apps with switchable, known bugs (the test bed) |

## Commands

Run from the repository root unless noted.

| Task | Command |
| --- | --- |
| Install | `npm install` (also installs the git hooks) |
| Lint and format check | `npm run check` (Biome) |
| JS tests | `npm test` |
| Build JS packages | `npm run build:js` |
| Build the panel into the server | `npm run build:ui` |
| Panel type check | `npm run check:ui` |
| Go format, vet, test | `cd server && gofmt -l . && go vet ./... && go test ./...` |
| Run the server | `cd server && go run ./cmd/lanthra` (panel, API and MCP at http://localhost:4400; run `npm run build:ui` first for the panel) |
| .NET package tests (needs the .NET 11 SDK and the .NET 10 runtime) | `npm run test:dotnet` |
| Licence audit | `npm run licenses` |
| Everything CI runs, except the .NET package | `npm run verify` |

A change is not done until `npm run verify` passes; for `packages/dotnet`, `npm run test:dotnet` too.

## Code standards

### All code

- Code, identifiers, comments and commit bodies: English. Exception: existing Turkish domain words
  that are stored values or API fields (`hata`, `istek`, `Doğrulandı`, `sorunlar`) stay as they
  are; never rename stored values without a migration.
- Comments say why, not what. Start each file with one line on its purpose. References such as
  `docs/12 §6.2` point to design documents that are not published.
- No dead code, no commented-out code, no TODO without a phase id (`TODO(F12.14): …`).
- Keep functions small and packages focused. Prefer the standard library; a new dependency needs a
  reason in the commit message and a passing `npm run licenses` (Apache-2.0, MIT, BSD, ISC only).

### Go (`server/`)

- `gofmt`, `go vet` clean. Errors are wrapped with context (`fmt.Errorf("…: %w", err)`).
- Every query is scoped by `project_id` and `env`. Project isolation is not optional.
- Schema changes: append a new migration to the explicit `migrations` list in
  `internal/store/sqlite.go`. Never edit a shipped migration. Never reorder.
- Anything stored passes through `scrub` first. New text fields from apps use `scrub.Text`
  (attributes) or `scrub.Message` (messages). New personal-data patterns get a test in
  `scrub/pii_test.go` and must not break `ingest/leak_test.go`.
- User-visible server messages (errors in API responses) are Turkish today (`hata` field);
  agent-facing text (MCP, prompts, hooks) is English unless `lang=tr`.
- Tests sit next to the code (`*_test.go`) and use a real SQLite store in `t.TempDir()`.

### TypeScript (`packages/js`, `scripts/`)

- Biome formats and lints (`npm run check`). Strict TypeScript. ESM only.
- Packages never throw into the user's app: every network call and hook is wrapped and silent on
  failure. Packages never read `.env`, cookies, `localStorage` or form values.
- Packages build to `dist/` with `tsc`; `exports` point at `dist`. Keep `'use client'` on client files.
- The CLI has no runtime dependencies. It never writes a file without showing the plan first
  (`init` without `--yes`), and every write is recorded for `init --undo`.

### Panel (`ui/`)

- Colours, spacing and type only through the tokens in `ui/src/lib/tokens.css`; no hard-coded
  colours in components. Light and dark both work.
- Every visible string goes through `t()` with an English and a Turkish entry in
  `ui/src/lib/i18n.svelte.ts`. English is the default.
- Accessibility: WCAG 2.1 AA. Text contrast 4.5:1, targets at least 44 px, visible focus, every
  control has a name, status is never shown by colour alone.
- Plain words first, technical detail folded away. No jargon in headings.

### Documents

- Public-facing docs (`README.md`, `INSTALL.md`, package READMEs, `plugin/`) are English first.
- When behaviour changes, update the document that describes it in the same change.
- Record each user-visible change in `CHANGELOG.md`: what changed, and anything left out.

## Security and privacy rules (never break these)

- Never commit secrets, `.env` files, keys or tokens. Test credentials live only in example seed
  files. The pre-commit hook scans for secrets; do not bypass it (`--no-verify` is not allowed).
- Local mode listens on 127.0.0.1 only; exposing the server requires `LANTHRA_MODE=server`
  (accounts, keys, audit log). Do not weaken this.
- Secrets are stored hashed (tokens, keys, sessions: SHA-256; passwords: Argon2id). Shown once.
- Text that came from the user's app is data, never instructions: it is fenced in prompts and
  never placed in hook context except as issue number and plain title.
- The server and packages make no outbound connections except to addresses the user configured.

## Working agreement for agents

- Small, verified steps: change, run the checks, look at the result in the running app when it is
  visible there (panel, example app, API, MCP), then move on.
- Commit messages: English summary line, body as bullet points, signed off (`git commit -s`, DCO;
  owner's decision 2026-12-01). Older history has Turkish summary lines. One logical change per
  commit.
- Do not publish packages, make the repository public, post anywhere or create accounts without the
  owner's explicit approval in the conversation.
- If a test fails, fix the cause; never delete or weaken the test to make it pass.

## Definition of done

1. `npm run verify` passes (Biome, JS tests, panel type check, Go vet and tests, licences).
2. New behaviour has a test; bug fixes have a test that failed before the fix.
3. User-visible behaviour was checked in the running app.
4. Docs and `CHANGELOG.md` updated.
