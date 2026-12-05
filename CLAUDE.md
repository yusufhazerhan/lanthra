@AGENTS.md

## Claude Code specifics

- Project hooks in `.claude/settings.json` format every file you edit (`gofmt` for Go, Biome for
  TypeScript/JSON/CSS) and block edits that would write secrets, `.env` files or generated output.
  If a hook blocks an edit, read its message and fix the cause; do not work around it.
- Use the Lanthra MCP tools on the example apps to check your own changes end to end.
- Long-running servers (Lanthra, example apps) go in the background; stop them when done.
