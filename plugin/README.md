# Lanthra for Claude Code

Lanthra shows what broke in your app in plain words, hands the fix to Claude, and checks the fix
worked from real use. This plugin adds two commands:

- `/lanthra:setup`: installs and connects Lanthra in the current project (Next.js, Node.js servers,
  ASP.NET Core, Expo),
  starts the local panel and checks the result with `lanthra doctor`.
- `/lanthra:fix`: takes the open problems one by one, fixes them, and waits for Lanthra to confirm.

## Install

```
/plugin marketplace add yusufhazerhan/lanthra
/plugin install lanthra@lanthra
```

Then, in your app's folder, run `/lanthra:setup` or just say "Install Lanthra in this project".

Without the plugin, any agent can do the same from one line:
"Install Lanthra in this project by following https://raw.githubusercontent.com/yusufhazerhan/lanthra/main/INSTALL.md".

## What it runs, sends and downloads

- **Runs:** `/lanthra:setup` runs the `lanthra` command from npm with `npx`. It adds Lanthra to your
  app, installs its packages and starts a server on your machine (127.0.0.1). `/lanthra:fix` edits
  your code to fix a problem.
- **Downloads:** the `lanthra` command and the `@lanthra` packages, from the npm registry.
- **Sends:** your app's activity goes to the Lanthra server on your machine and is cleaned of personal
  data it recognises before it is stored. Claude sees the details of a problem when it fixes it, and
  sends Lanthra a short summary of the fix. Nothing goes to Lanthra's makers.

Privacy: [privacy policy](https://github.com/yusufhazerhan/lanthra/blob/main/PRIVACY.md).

The agent tools themselves come from the project's `.mcp.json`, which `lanthra init` writes, so
they work the same with or without this plugin.
