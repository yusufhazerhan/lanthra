# Running Lanthra for a live app

Locally, Lanthra needs no setup: `npx lanthra dev` listens on 127.0.0.1 with no accounts. To watch
an app that real people use, run Lanthra in **server mode** on a machine the app can reach. This
folder is a ready setup: Lanthra behind [Caddy](https://caddyserver.com), which gets HTTPS
certificates automatically.

On a server that runs [Dokploy](https://dokploy.com), use [`dokploy/`](dokploy/README.md) instead: Dokploy brings its own
proxy and certificates.

## 1. Start the server

Requirements: a machine with Docker, a DNS name pointing at it, ports 80 and 443 open.

```
cd deploy
cp .env.example .env        # set LANTHRA_DOMAIN, LANTHRA_PROJECT, LANTHRA_APP_ORIGINS
docker compose up -d
docker compose logs lanthra | grep kurulum_kodu
```

Open `https://<your domain>/welcome` and create the first admin account with the one-time setup
code from the log. The code works once, and only while no account exists.

## 2. Create keys

In the panel, open **Settings → Ingest keys** and create two keys for your project:

| Key | Where it goes | What it can do |
| --- | --- | --- |
| Secret (`lth_sec_…`) | Your app server's environment: `LANTHRA_KEY` | Send server data, upload source maps |
| Public (`lth_pub_…`) | Your app build: `NEXT_PUBLIC_LANTHRA_KEY` | Send browser events only |

A key decides which project its data belongs to. Keys are shown once; store the secret key in
your hosting provider's secret settings, never in a file in your repository.

## 3. Point the app at it

Set these on your app (for example in Vercel's project settings):

```
LANTHRA_ENDPOINT=https://lanthra.example.com
LANTHRA_KEY=lth_sec_…
NEXT_PUBLIC_LANTHRA_ENDPOINT=https://lanthra.example.com
NEXT_PUBLIC_LANTHRA_KEY=lth_pub_…
```

The environment name defaults to `canli` (production) for production builds; set `LANTHRA_ENV` and
`NEXT_PUBLIC_LANTHRA_ENV` to the same value for a staging deployment. Browser data is accepted only
from the origins listed in `LANTHRA_APP_ORIGINS`.

Step by step for Dokploy, Vercel and Railway: [connect-hosting.md](connect-hosting.md).

## 4. Source maps, so errors point at your code

Production code is minified. Upload its source maps after each build:

```
# next.config: productionBrowserSourceMaps: true
next build
npx lanthra sourcemaps upload --delete
```

`--delete` removes the `.map` files from the build after uploading, so your site does not serve
your source code. The release defaults to `VERCEL_GIT_COMMIT_SHA` or the git commit; the app reports
the same release, so errors resolve with the maps of the version that is actually running.

## 5. Connect your agent

Create a personal token in **Settings → Personal tokens** (scope "Read and act on issues"), put it in
your shell environment as `LANTHRA_TOKEN`, and run `npx lanthra init --endpoint https://lanthra.example.com`
in the app's repository. The project's `.mcp.json` then reads the token from the environment; the
token itself is never written to a file.

## 6. Alerts and workspaces (optional)

- **Alerts:** in **Settings → Alerts**, paste a Slack, Discord or web hook address and press "Send a
  test". For e-mail, set the `LANTHRA_SMTP_…` values in `.env` and run `docker compose up -d`.
- **Workspaces:** when not everyone should see every project, for example because each customer has
  their own app, group projects in **Settings → Workspaces** and add people to them. From the first
  workspace on, people who are not server admins see only the projects of their own workspaces.

Both need a server version newer than 0.1.2.

## Operations

| Task | How |
| --- | --- |
| Backup (while running) | `docker compose exec lanthra /lanthra backup /data/backups/$(date +%F)`, then copy the folder off the machine |
| Restore | Stop Lanthra, `docker compose run --rm lanthra /lanthra restore /data/backups/<date> --force`, start again |
| Upgrade | Set `LANTHRA_VERSION` in `.env` to the new version, then `docker compose up -d --build`. Before a schema change, the server keeps a copy of the old database next to it (`lanthra-yukseltme-oncesi-v<N>.db`) |
| Monitor | `GET /metrics` (Prometheus format) with a read-only personal token as bearer |
| Retention | `LANTHRA_RETENTION_HOURS` (default here: 14 days) and `LANTHRA_MAX_DISK_MB` (oldest raw data goes first) |
| Sampling | On by default in server mode: errors, slow runs, new variants and runs awaiting verification are always kept; counts stay exact. See `server/README.md` |
| Quota | `LANTHRA_PROJECT_SPANS_PER_SEC` (default 2000 per project); over it, senders are asked to retry later |
| Alerts | `lanthra_alerts_24h` in `/metrics` counts sent and failed ones; Settings → Alerts lists the latest |
| Audit log | Settings → Audit log: sign-ins, keys, tokens, workspaces, alert rules, issue actions |

## Security checklist

- [ ] The server is reachable only through HTTPS (Caddy); port 4400 is not published.
- [ ] `LANTHRA_TRUSTED_PROXIES` covers only your proxy.
- [ ] `LANTHRA_APP_ORIGINS` lists only your app's origins.
- [ ] The first admin uses a strong password; other people get the least role they need.
- [ ] The secret key lives only in your app host's secret settings.
- [ ] Backups are private: they hold web hook addresses and their signing keys.
- [ ] Backups are copied off the machine and a restore has been tried once.
