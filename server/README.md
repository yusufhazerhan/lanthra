# Lanthra server

One Go binary with a SQLite store. It needs Go 1.26.12 or newer to build, and no CGO.

- [Run it](#run-it) · [Settings](#settings) · [Server mode](#server-mode-for-a-live-app) ·
  [Endpoints](#endpoints) · [Packages](#packages) · [Commands](#commands)

Some stored values, API fields and log messages are Turkish (`sorunlar` = issues, `hata` = error,
`Yeni` = new, `Doğrulandı` = verified, `yerel` = local, `canli` = production). They are part of the
API, so they stay as they are.

## Run it

```
cd server
go run ./cmd/lanthra
```

The API is at `http://127.0.0.1:4400`, OTLP/HTTP is accepted on both `4400` and `4318`, and data is
kept in `~/.lanthra/data/lanthra.db`. To have the panel in your own build, run `npm run build:ui` in
the repository root first.

## Settings

| Environment variable | Default | Meaning |
| --- | --- | --- |
| `LANTHRA_MODE` | `local` | `local`: 127.0.0.1 only, no sign-in. `server`: sign-in, ingest keys and an audit log (see below) |
| `LANTHRA_BIND` | `127.0.0.1` | Address to listen on. Local mode refuses anything but 127.0.0.1 (except in a container); use `LANTHRA_MODE=server` to open it up |
| `LANTHRA_PORT` | `4400` | Panel, API, MCP and OTLP/HTTP |
| `LANTHRA_OTLP_PORT` | `4318` | The standard OTLP/HTTP port; `0` turns it off |
| `LANTHRA_DATA_DIR` | `~/.lanthra/data` | Folder of the SQLite file |
| `LANTHRA_PROJECT` | `varsayilan` | Project for data that does not send `lanthra.project` |
| `LANTHRA_ENV` | `yerel` (`canli` in server mode) | Environment for data that does not name one |
| `LANTHRA_RETENTION_HOURS` | `72` | How long raw data is kept |
| `LANTHRA_MAX_BODY_MB` | `16` | OTLP body limit |
| `LANTHRA_ALLOWED_ORIGINS` | local origins | Origins allowed to send browser data, comma separated |
| `LANTHRA_LANG` | `en` | Language of prompts for the agent (`en`, `tr`) |
| `LANTHRA_TRUSTED_PROXIES` | empty | Reverse proxy addresses (IP or CIDR, comma separated). `X-Forwarded-*` headers are trusted only from these |
| `LANTHRA_SAMPLING` | `on` in server mode, `off` locally | Tail sampling (see below) |
| `LANTHRA_SAMPLE_BASE_RATE` | `0.05` | Share of ordinary traces kept |
| `LANTHRA_SAMPLE_FLOOR` | `10` | Traces always kept per flow per hour |
| `LANTHRA_SLOW_MS` | `3000` | Traces slower than this are always kept |
| `LANTHRA_PROJECT_SPANS_PER_SEC` | `2000` in server mode, `0` (no limit) locally | Ingest quota per project; above it the answer is 429 with `Retry-After` |
| `LANTHRA_MAX_DISK_MB` | `0` (no limit) | Above this size the oldest raw data is deleted; a warning comes at 80% |
| `LANTHRA_PUBLIC_URL` | empty | The panel's address, such as `https://lanthra.example.com`, for the links in alerts |
| `LANTHRA_SMTP_HOST`, `LANTHRA_SMTP_FROM` | empty | Your mail server and the sender (`Lanthra <alerts@example.com>`); together they turn e-mail alerts on (server mode) |
| `LANTHRA_SMTP_PORT` | `587` | `587` uses STARTTLS when the server offers it, `465` is TLS from the start |
| `LANTHRA_SMTP_USER`, `LANTHRA_SMTP_PASSWORD` | empty | Sign-in for the mail server; never sent without TLS, except to localhost |
| `LANTHRA_ALERT_ALLOW_PRIVATE` | empty | `1` lets web hooks reach this machine and private networks, for a chat server next to Lanthra |
| `LANTHRA_TLS_CERT`, `LANTHRA_TLS_KEY` | empty | Given together, the server terminates TLS itself. A reverse proxy is the recommended way |

## Server mode (for a live app)

Lanthra is not only for your own machine. With `LANTHRA_MODE=server` the same binary watches an app
that real people use. [deploy/](../deploy/README.md) has ready setups with automatic HTTPS. What it
adds:

- **First start:** while no account exists, the log shows a one-time `kurulum_kodu` (setup code). Use
  it on the panel's `/welcome` page to create the first admin. It stops working after that.
- **Sign-in:** e-mail and password. Passwords have at least 12 characters and are stored with
  Argon2id. After 5 failed attempts an account locks for 15 minutes; one IP address gets at most 20
  failed attempts in 15 minutes. The session cookie is `HttpOnly`, `Secure` and `SameSite=Lax`.
  A session lasts 12 hours idle and 7 days at most. Changes made with the cookie must come from the
  same origin.
- **Personal token** (`lth_pat_…`): for the API, MCP and hooks, in an `Authorization: Bearer` header.
  Its scope is `read` or `write`; `read` also closes the MCP tools that write
  (`mark_fix_attempted`, `ignore_issue`).
- **Ingest keys** belong to one project:
  - Secret, `lth_sec_…`: for OTLP and the server packages, sent in the `x-lanthra-key` header. The
    package reads it from `LANTHRA_KEY`.
  - Public, `lth_pub_…`: for `/ingest/browser` only, carried in the path as
    `/ingest/browser/<key>`. Give it to the app as `NEXT_PUBLIC_LANTHRA_KEY`.

  The key decides the project: the data's own `lanthra.project` is ignored. Revoking a key takes
  effect after 24 hours by default, or at once if you choose so.
- **Roles:** `viewer` (sees), `developer` (acts on issues), `admin` (keys, people, audit log). Roles
  apply to the whole server until it has workspaces.
- **Workspaces** group projects and the people who may see them. A project is in one workspace at most.
  Once the server has a workspace:
  - A person sees only the projects of the workspaces they are in, with their role there. Any other
    project looks as if it does not exist, in the panel, the API, MCP and hooks.
  - A workspace's admin manages its ingest keys, data deletion and alerts.
  - Server admins see and may do everything, and only they see projects in no workspace, create
    accounts, open workspaces and read `/metrics` and the audit log.
  - Deleting a workspace keeps its projects and their data. After the last one is deleted, everyone who
    signs in sees every project again.
- **Alerts** go out when an issue is new, comes back after it was verified, or happens again after a
  fix; slowness and verification are optional. Each workspace has its own rules; projects in no
  workspace share one set.
  - E-mail goes to people with an active account in the workspace. Each chooses what they want.
  - Web hooks: Slack, Discord, or your own service. Your own gets JSON with the headers
    `X-Lanthra-Event`, `X-Lanthra-Timestamp` and `X-Lanthra-Signature`: `sha256=` and the hex
    HMAC-SHA256 of `<timestamp>.<body>` with the `whsec_…` key shown when you add the hook.
  - The same alert goes to the same place at most once an hour by default. In quiet hours nothing is
    sent, not even later. A failed delivery is tried three times.
  - An alert holds Lanthra's plain title, counts and links, never the app's own error text.
  - Web hook addresses and their signing keys are stored as they are, because sending needs them. The
    panel shows only a masked address. Treat backups as secret.
  - Redirects are not followed, and private addresses are refused.
- **The audit log** records sign-ins (failed ones too), the first admin, creating and revoking tokens
  and keys, adding people, password changes, changes to workspaces and alert rules, and sending an issue or changing its state. It is in the
  panel under Settings → Audit log.
- **Personal data:** every text field is cleaned before it is stored: e-mail, Turkish national id
  (checksum), card (Luhn), IBAN (mod 97), phone, JWT, `Bearer`, known key prefixes, passwords in
  connection strings, private key blocks, and pairs such as `parola=` and `token=`. In error
  messages, high-entropy strings (upper case, lower case and digits mixed, 32 characters or more) are
  masked too. IP addresses are shortened (IPv4 /24, IPv6 /48). User ids (`enduser.id`,
  `lanthra.setUser` in the browser) are stored as a salted hash; the salt is the `kullanici-tuzu` file
  in the data folder. Without that file, deleting by user can no longer find old data.
- **Tail sampling:** a summary of every trace (`flow_runs`) is kept, so counts, error rates and
  verification stay exact. The decision is made once a trace has been quiet for 30 seconds.
  - Always kept: traces with errors, traces of a flow awaiting verification, slow traces (above the
    threshold or the flow's p95), new shapes, and the first 10 traces per flow per hour.
  - The rest is kept at the base rate.
  - The raw record of a dropped trace is deleted, and parts that arrive later are dropped too.
  - The panel marks these traces as summary only.
- **Head sampling** (in the app, optional): set `LANTHRA_SAMPLE_RATE` and
  `NEXT_PUBLIC_LANTHRA_SAMPLE_RATE` to the same rate. Counts are scaled by `1/rate` and shown with `~`
  as estimates.
- **Open without sign-in:** `/healthz`, `/api/auth/*`, the panel's files, and the ingest endpoints,
  which are guarded by keys. Everything else needs sign-in.

## Endpoints

| Endpoint | What |
| --- | --- |
| `POST /v1/traces` | OTLP traces: protobuf or JSON, gzipped or not |
| `POST /v1/logs`, `/v1/metrics` | Accepted, not stored yet |
| `GET /healthz` | Liveness |
| `GET /readyz` | Readiness: queue, storage and ingest counters |
| `POST /api/data/erase` | Delete one person's data: `{"session": "..."}` or `{"user": "<the app's user id>"}` (admin) |
| `GET /metrics` | Server metrics in Prometheus format (a read token in server mode) |
| `POST /ingest/sourcemaps?release=&path=` | Source map upload (the secret key in server mode) |
| `GET /api/sourcemaps` | Uploaded releases |
| `/mcp?project=&env=` | MCP (streamable HTTP): `get_setup_status`, `list_issues`, `get_issue`, `list_flows`, `get_flow`, `get_trace`, `mark_fix_attempted`, `verify_fix`, `ignore_issue`. Without project and env, the server's defaults |
| `GET /api/envs` | The project's environments |
| `GET /api/auth/state`, `POST /api/auth/{setup,login,logout,password}` | Server mode sign-in |
| `GET/POST /api/tokens`, `DELETE /api/tokens/{id}` | Personal tokens |
| `GET/POST /api/keys`, `POST /api/keys/{id}/revoke` | Ingest keys (admin) |
| `GET/POST /api/users`, `GET /api/audit` | People and the audit log (admin) |
| `GET/POST /api/workspaces`, `DELETE /api/workspaces/{id}` | Workspaces: your own, or all of them for a server admin, who also opens and deletes them (signed-in session only) |
| `POST /api/workspaces/{id}/projects`, `DELETE …/projects/{project}`, `POST …/members`, `DELETE …/members/{email}` | What is in a workspace and who (server admin) |
| `GET /api/alerts/{workspace}`, `PUT …/me`, `PUT …/settings`, `POST …/channels`, `DELETE …/channels/{id}`, `POST …/channels/{id}/test` | Alert rules, your own e-mail alerts and web hooks; workspace `0` is the projects in none (signed-in session only) |
| `GET /api/setup` | Setup screen: which services send data, when the agent tools and hooks were last used |
| `POST /api/hooks/{agent}/{event}` | Agent hook (`user-prompt-submit`, `session-start`): short context for the session |
| `GET /api/version` | Version, schema version, and the project and environment the panel shows (used by `lanthra doctor`) |
| `GET /api/traces?limit=50&project=&env=` | Recent traces |
| `GET /api/traces/{trace_id}` | Every span and exception of one trace |
| `POST /ingest/browser` | Events from `@lanthra/browser` (action, request, page load, error) |
| `GET /api/flows`, `GET /api/flows/{id}` | Flows: steps, variants, recent runs |
| `GET /api/issues`, `GET /api/issues/{n}` | Issues: title, step, file:line, occurrences, state history |
| `POST /api/issues/{n}/state` | `{"state": "Yok sayıldı"}` or `{"state": "yok_sayildi"}` (ignored); the changes the panel allows |
| `GET /api/issues/{n}/prompt?lang=en` | The issue's ready prompt (long and short) with `claude-cli://` and `vscode://` links; a preview that sends nothing |
| `POST /api/issues/{n}/dispatch` | `{"via": "baglanti" \| "vscode" \| "kopya" \| "mcp", "note": "…"}` (link, VS Code, copy, MCP): records the hand-off; the issue becomes `Gönderildi` (sent) |

## Packages

| Package | Job |
| --- | --- |
| `lanthra` | Assembles the server; the surface for programs that embed it, with the extension points in `extend.go` |
| `internal/config` | Settings from environment variables |
| `internal/ingest` | OTLP/HTTP and browser ingest: gzip, size limit, CORS, quota, 503 with `Retry-After` |
| `internal/normalize` | Turns old and new OpenTelemetry names into one field, Supabase REST calls into data steps, and separates exceptions |
| `internal/scrub` | Masks headers, query values, SQL literals, e-mails, tokens and other personal data |
| `internal/store` | Storage interface, SQLite implementation, migrations, write queue, retention |
| `internal/auth` | Accounts, sessions, tokens, ingest keys, audit log |
| `internal/workspaces` | Who sees which project once the server has workspaces, and their API |
| `internal/alerts` | Alert rules, e-mail and web hooks, and their API |
| `internal/api` | REST API, health and raw reads |
| `internal/flows`, `flows/engine` | Flow extraction, the incremental engine and tail sampling |
| `internal/issues`, `internal/symbolicate`, `internal/sourcemaps` | Root cause, fingerprint and noise rules; stack parsing and source maps |
| `internal/plain` | Plain-language catalog, step and flow names |
| `internal/prompt`, `dispatch`, `mcp` | Prompts, hand-off to the agent, MCP server |
| `internal/web` | Serves the panel (built from `ui/`) |

Not there yet: OTLP/gRPC, and storing logs and metrics.

## Commands

| Command | What it does |
| --- | --- |
| `lanthra` | Starts the server |
| `lanthra backup <folder>` | A consistent backup while running: database, user salt, source maps |
| `lanthra restore <folder> [--force]` | Restores into a stopped server; `--force` moves the current data aside |
| `lanthra health` | Checks `/healthz` (the container's HEALTHCHECK) |
| `lanthra version` | Version |

Before moving to a version with a new schema, the server keeps a copy of the old database next to it
as `lanthra-yukseltme-oncesi-v<N>.db` (the last 3).
