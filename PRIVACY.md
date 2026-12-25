# Privacy policy

Last updated: 25 December 2026. Applies to the Lanthra server, panel, packages, command line and
Claude Code plugin in this repository.

**In short:** Lanthra runs on your own machine or your own server. The people who make Lanthra do not
receive your data: there is no Lanthra cloud, no account with us and no telemetry.

## What Lanthra records

Lanthra records how the app you connect it to is used, so it can show what broke:

- Clicks and screens: the route, and the label of what was clicked. The label is the element's
  `data-lanthra` value, its accessible name or its visible text, up to 80 characters.
- Requests: address, method, status and duration. Values in the query string are masked.
- Database calls: the query with its values replaced by placeholders, and its duration.
- Errors: type, message and stack trace.
- A random session id, which the browser package keeps in the tab's `sessionStorage`. If your app
  calls `lanthra.setUser`, also a user id, stored only as a salted hash.
- On mobile apps, the version of the operating system and of your app.
- What your agent reports about a fix: a short summary, the files it changed and the commit.

The browser package does not read cookies, `localStorage` or what people type into text fields.

In server mode Lanthra also stores the accounts you create (e-mail address, password as an Argon2id
hash), sessions and an audit log.

## Personal data is cleaned before it is stored

Text from your app is cleaned before storage: e-mail addresses, phone numbers, card numbers, IBANs, Turkish
national ids, passwords, tokens and keys are masked, and IP addresses are shortened. Cookies
and credential fields such as `authorization` are dropped.

This works by recognising patterns, so it cannot catch everything. A person's name in a button or an
error message, for example, is not recognised. Do not treat the stored data as anonymous.

`LANTHRA_DEBUG_DUMP_DIR`, a development setting that is off by default, saves incoming data without
cleaning it.

## Where it is stored, and for how long

Everything is in one folder on the machine that runs the server, `~/.lanthra/data` by default.

- **Raw data** (requests, errors, runs) is deleted after 72 hours by default. Change this with
  `LANTHRA_RETENTION_HOURS`.
- **Issues and flows** stay until you delete the data folder. This includes an issue's error message,
  its history and your agent's fix reports.
- **Upgrade copies:** before a database upgrade Lanthra keeps a copy of the old database in the same
  folder, at most three.

## Where data goes

Lanthra sends nothing to its makers. Data leaves the server only in these cases:

- **Your agent.** When your agent (Claude Code, Codex, Cursor) asks for an issue, the cleaned details
  go to it, and so to the company that provides it, under that company's terms.
- **Addresses you configure.** In server mode an admin can turn on alerts by e-mail, Slack, Discord or
  a web hook. An alert holds a plain title, counts and links, never your app's own error text.
- **Your own Lanthra server.** Apps send their data to the address you set; by default that is the
  same machine.

Installing Lanthra downloads its packages from the npm registry (NuGet for ASP.NET Core). The registry
sees that download as it does any other.

## Deleting data

- One person: in server mode, "Delete a person's data" under Settings in the panel removes the recorded
  traces of a user id or a session. In local mode the same is done with `POST /api/data/erase`. Issues
  stay, and so do older upgrade copies and your own backups.
- Everything: stop Lanthra and delete the data folder.
- `npx lanthra init --undo` takes Lanthra out of your app. It does not delete recorded data.

## If you use Lanthra on a live app

You run the server, so you decide what is collected and are responsible for telling your users and for
any consent the law asks for. Lanthra's makers have no access to that data.

## Children

Lanthra is a tool for people who build software. It is not meant for anyone under 18.

## Changes and questions

Changes to this policy are made in this file, and its history shows them. For questions,
[open an issue](https://github.com/yusufhazerhan/lanthra/issues); do not put personal data in it. For
security problems, follow [SECURITY.md](SECURITY.md).
