# Running Lanthra on Dokploy

[Dokploy](https://dokploy.com) brings its own reverse proxy (Traefik) and HTTPS certificates, so
this setup has no Caddy: one service, one port (4400 serves the panel, the API, MCP and OTLP
ingest), one named volume for data. For a plain server without Dokploy, use [`../README.md`](../README.md).

Checked against the Dokploy documentation on 2026-12-01 (Docker Compose, Domains, Volume Backups).

## 1. Before you start

- A DNS record for the domain you will use (for example `lanthra.example.com`) pointing at the
  Dokploy server. Create it **before** adding the domain in Dokploy; otherwise the certificate is
  not issued.
- Find the subnet of Dokploy's network on the server; Lanthra trusts forwarded client addresses
  only from there:

  ```
  docker network inspect dokploy-network --format '{{(index .IPAM.Config 0).Subnet}}'
  ```

## 2. Create the app

1. In Dokploy: **Create Service → Compose**, type **Docker Compose**.
2. Source: this Git repository, branch `main`, compose path `./deploy/dokploy/compose.yaml`.
3. **Environment** tab. Dokploy writes these to a `.env` file next to the compose file; the compose
   file passes them on with `${…}`:

   | Variable | Example | What it does |
   | --- | --- | --- |
   | `LANTHRA_PROJECT` | `app` | Default project name for the first keys |
   | `LANTHRA_APP_ORIGINS` | `https://www.example.com,https://app.example.com` | Origins allowed to send browser data |
   | `LANTHRA_PUBLIC_URL` | `https://lanthra.example.com` | Optional: the panel's address, for the links in alerts |
   | `LANTHRA_SMTP_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_FROM` | your mail server | Optional: e-mail alerts |
   | `LANTHRA_TRUSTED_PROXIES` | the subnet from step 1, e.g. `10.0.1.0/24` | Where Traefik's requests come from. Default `10.0.0.0/8,172.16.0.0/12` is wide; narrow it |
   | `LANTHRA_RETENTION_HOURS` | `336` | How long raw data is kept (default here: 14 days) |
   | `LANTHRA_MAX_DISK_MB` | `20000` | Oldest raw data is deleted above this size |
   | `LANTHRA_PROJECT_SPANS_PER_SEC` | `2000` | Ingest quota per project |
   | `LANTHRA_LANG` | `en` or `tr` | Language of prompts for agents |
   | `LANTHRA_VERSION` | `0.1.3` | The released Lanthra version to install (build argument) |

   The only secret here is the mail server password, if you use e-mail alerts. Accounts, keys and
   tokens are created in the panel and stored hashed.
4. **Domains** tab → Add Domain: host `lanthra.example.com`, service `lanthra`, container port
   `4400`, HTTPS on, certificate Let's Encrypt. Dokploy adds the Traefik labels and joins the
   service to `dokploy-network`; use **Preview Compose** to see the result.
5. **Deploy.** After any domain change, deploy again.

## 3. First sign-in

The first start writes a one-time setup code to the log. In Dokploy open the app's **Logs** and
look for `kurulum_kodu`, then open `https://lanthra.example.com/welcome` and create the first admin
account with it. The code works once, and only while no account exists.

## 4. Connect apps and agents

Same as the plain server setup: create a secret and a public ingest key per project in
**Settings → Ingest keys**, point the app at `https://lanthra.example.com`
(`LANTHRA_ENDPOINT`, `LANTHRA_KEY`, `NEXT_PUBLIC_LANTHRA_ENDPOINT`, `NEXT_PUBLIC_LANTHRA_KEY`) and
give your agent a personal token. Details: [`../README.md`](../README.md) sections 2–5. OTLP goes to
the same domain (`https://lanthra.example.com/v1/traces`); there is no second port.

## 5. Operations

| Task | How |
| --- | --- |
| Health | The compose health check runs `/lanthra health`; `GET /healthz` answers without login. A failing health check also stops the domain from working in Dokploy |
| Backup | Dokploy **Volume Backups** on the named volume `lanthra-data` (Dokploy names it `<appName>_lanthra-data`). For a consistent copy while running: `/lanthra backup /data/backups/<date>` in the container's terminal, then back up the volume |
| Restore | Stop the app, run `/lanthra restore /data/backups/<date> --force` in a one-off container with the volume, start again ([`../README.md`](../README.md)) |
| Upgrade | Set `LANTHRA_VERSION` to the new version and redeploy. Before a schema change the server keeps a copy of the old database next to it |
| Monitor | `GET /metrics` with a read-only personal token as bearer |

Do not delete the compose service unless you mean to lose the data: the volume goes with it if
you tick "delete volumes".

## Security checklist

- [ ] The domain serves HTTPS only; no host port is published (the compose file uses `expose`).
- [ ] `LANTHRA_TRUSTED_PROXIES` is the `dokploy-network` subnet, not the wide default.
- [ ] `LANTHRA_APP_ORIGINS` lists only your apps' origins.
- [ ] The first admin has a strong password; others get the least role they need.
- [ ] Volume backups are on and a restore has been tried once.
