# Connecting a live app to Lanthra

Your app runs somewhere (Dokploy, Vercel, Railway, your own server). Lanthra runs on a server
you reach over HTTPS: your own ([README.md](README.md)) or one that runs
[Dokploy](dokploy/README.md). Connecting the two is only environment variables on the app; no code changes beyond
the normal install (`npx lanthra init`).

## What the app needs

| Variable | Value | Where |
| --- | --- | --- |
| `LANTHRA_ENDPOINT` | `https://lanthra.example.com` | server side |
| `LANTHRA_KEY` | the project's secret key, `lth_sec_…` (Settings → Ingest keys) | server side, secret |
| `NEXT_PUBLIC_LANTHRA_ENDPOINT` | same address | browser build (Next.js; other frameworks use their public prefix) |
| `NEXT_PUBLIC_LANTHRA_KEY` | the project's public key, `lth_pub_…` | browser build; not a secret |
| `LANTHRA_ENV` | `canli` (default for production builds) or `staging` | optional |
| `LANTHRA_RELEASE` | the deployed commit | optional where the host reports it (below) |

On the Lanthra side, add the app's address (`https://shop.example.com`) to `LANTHRA_APP_ORIGINS`
(the compose files pass it on as `LANTHRA_ALLOWED_ORIGINS`) so browser data is accepted.

The release matters on a live server: Lanthra verifies a fix only from traffic of a release
deployed **after** the fix. Without a release it falls back to "runs after the fix" and says so.

## Dokploy

1. Open the app (not Lanthra) in Dokploy → **Environment**, add the variables above, save.
2. Redeploy. Browser variables (`NEXT_PUBLIC_…`) are read at build time, so a redeploy is needed.
3. Release: Dokploy passes the commit as `DOKPLOY_COMMIT_HASH` during the build; the Lanthra
   packages read it. With Nixpacks or Railpack it is also there at run time. With a Dockerfile,
   carry it into the image:

   ```dockerfile
   ARG DOKPLOY_COMMIT_HASH
   ENV LANTHRA_RELEASE=$DOKPLOY_COMMIT_HASH
   ```

   (Documented in a Dokploy docs change that was not merged when this was written; if the
   variable is empty or `unknown`, set `LANTHRA_RELEASE` in your build instead.)
4. If Lanthra runs on the same Dokploy server, still use its public HTTPS address: the app's
   browser part sends from users' browsers.

## Vercel

1. Project → Settings → Environment Variables: add the variables above for **Production** (and
   Preview with `LANTHRA_ENV=preview`, if you want previews watched).
2. Redeploy. The release comes from `VERCEL_GIT_COMMIT_SHA` automatically.

## Railway

1. Service → Variables: add the variables above.
2. The release comes from `RAILWAY_GIT_COMMIT_SHA`, which Railway sets for deploys triggered from
   GitHub. Deploys from the CLI (`railway up`) do not get it; set `LANTHRA_RELEASE` there.

## Any other host

Set the variables in whatever holds the app's environment, and `LANTHRA_RELEASE` to the commit
you deploy (for example `LANTHRA_RELEASE=$(git rev-parse HEAD)` in the build step).

## Check it

```sh
npx lanthra doctor --endpoint https://lanthra.example.com
```

Then open the app once and look at the panel's Setup page: the service shows up within seconds.

## When something breaks

Open the issue in the panel on the computer that has the code and send it to your agent. The first
time, the panel asks where the project lives on that computer and remembers it in that browser only. The agent gets the job
with the live release and is told to reproduce locally first and never to touch live data.
