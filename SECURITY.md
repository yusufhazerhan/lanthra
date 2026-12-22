# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems. Use GitHub's private vulnerability
reporting on this repository ("Security" → "Report a vulnerability"). We aim to answer within
3 working days and to ship a fix for high-severity issues within 14 days.

Useful details: affected version (`lanthra version`), mode (local or server), steps to reproduce,
and the impact you see.

## Supported versions

Only the latest minor release receives security fixes during the 0.x series.

## Design summary

- **Local mode** (default) listens on 127.0.0.1 only and refuses any other address.
- **Server mode** (`LANTHRA_MODE=server`) requires accounts:
  - Passwords are stored with Argon2id.
  - Sessions, tokens and keys are stored as SHA-256 hashes.
  - Cookies are `HttpOnly`, `Secure` and `SameSite=Lax`, with an origin check on changes.
  - Logins are rate-limited and accounts lock after repeated failures.
  - An audit log records security-relevant actions.
  - Workspaces limit people to their own projects. Server admins see every project.
- **Ingest keys** are per project: a public browser key that can only send browser events, and a
  secret server key. A key decides the project its data is stored in.
- **Personal data and secrets** are scrubbed before storage (see `server/internal/scrub`): e-mail,
  national id, card, IBAN, phone, tokens, keys, connection-string passwords. IP addresses are
  truncated, and user ids are stored as salted hashes. A leak test guards this.
- **Prompt injection:** text from the monitored app is treated as data. It is fenced in agent
  prompts and is never placed in agent hook context.
- **No outbound connections:** the server and packages connect only to addresses you configure. In
  server mode these include your mail server and the web hooks an admin adds for alerts. Web hooks
  cannot reach private or loopback addresses unless you allow it, and alerts never quote the app's
  own text. Web hook addresses and signing keys are stored unhashed, because sending needs them.
