# Contributing to Lanthra

Thanks for helping. The rules for code, tests, security and documents are in [AGENTS.md](AGENTS.md);
they apply to people and coding agents alike. This page is the short version for humans.

## Setup

Requirements: Node.js 20.9+, Go 1.26.12+, Git. Docker only if you work on the Supabase example.

```
npm install          # also points git at scripts/git-hooks (pre-commit checks)
npm run build:js
npm run build:ui
cd server && go run ./cmd/lanthra
```

Open http://localhost:4400. To see data, run an example app: `examples/kucuk-dukkan-next` (see its README).

## Before you open a pull request

- `npm run verify` passes.
- New behaviour has a test; a bug fix has a test that failed before.
- You checked the change in the running panel or example app.
- Docs that describe the behaviour are updated.
- Visible panel texts exist in English and Turkish (`ui/src/lib/i18n.svelte.ts`).

The pre-commit hook checks formatting, `go vet` and secrets on staged files. Please do not bypass it.

## Where to start

Good first areas: plain-language catalog entries (`server/internal/plain`), new scrub patterns with
tests (`server/internal/scrub`), example-app bug switches (`examples/`), translations.

## Licence and sign-off

By contributing you agree that your contribution is licensed under the Apache License 2.0
([LICENSE](LICENSE)).

Every commit carries a `Signed-off-by` line, which certifies the
[Developer Certificate of Origin](https://developercertificate.org/): you wrote the change or
otherwise have the right to submit it under the project's licence. Git adds the line for you:

```
git commit -s -m "Explain what changed"
```

Use the name and e-mail you want in the public history (GitHub's `noreply` address works).
Commit messages are in English: a short summary line, then a body if it helps.

## Versioning

Lanthra follows semantic versioning. During 0.x:

- The server, the `@lanthra/*` packages, the `lanthra` CLI and the Claude Code plugin share one
  version number and are released together.
- A newer server accepts data from older packages of the same minor version, and from the
  previous minor version. `lanthra doctor` warns when versions differ.
- Database schema changes only move forward. The server copies the old database aside
  (`lanthra-yukseltme-oncesi-v<N>.db`) before migrating, and refuses to open a database written by
  a newer version.
- MCP tool names and their required arguments do not change within a minor version; new optional
  arguments may appear.

### Preparing a release (maintainers)

```
node scripts/release/version.mjs <version>
npm install --package-lock-only --ignore-scripts
npm run build:js && npm run build:ui
node scripts/release/build.mjs            # release/packages/*.tgz and the lock file's checksums
node scripts/release/smoke.mjs            # installs and starts them here; CI does so on every system
```

Publish those exact `.tgz` files with `npm publish <file> --access public --provenance=false`
(provenance works only from GitHub Actions). Server packages go first; publish `lanthra` last, once npm
shows the others. The NuGet package also comes before `lanthra`, because `lanthra init` tells people
to install that exact version:

```
dotnet pack packages/dotnet/Lanthra.AspNetCore -o release/nuget
dotnet nuget push release/nuget/Lanthra.AspNetCore.<version>.nupkg --source https://api.nuget.org/v3/index.json --api-key <key>
```

Merge to `main` after that: the lock file and the Docker recipes refer to the published packages.
Until then, keep the version commit on a `release-*` branch, where CI also runs.
