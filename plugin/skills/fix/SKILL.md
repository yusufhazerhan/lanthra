---
name: fix
description: Fix the open problems Lanthra found in this app, one at a time, and confirm each fix from real use. Use when the user asks to fix what Lanthra found, fix Lanthra issues, or says something in the app is broken and Lanthra is set up.
---

# Fix what Lanthra found

Lanthra gives you MCP tools (server name `lanthra`). If they are not available, run
`npx lanthra doctor`; if it reports the server is down, start it with `npx lanthra dev`, and tell
the user the tools appear after the agent restarts.

## Loop

1. Call `list_issues` (no arguments lists the open ones). If the user named an issue number, take that one; otherwise take
   the first in the list (most recent and most frequent first). Tell the user in one line which
   problem you are fixing, in the plain words Lanthra gives.
2. Call `get_issue` with its number. It returns the full brief: what the user did, which step
   broke, the error, the exact file and line in this repo, and request details with secrets removed.
3. Read the code at that location and fix the cause, not the symptom. Keep the change small. Do not
   silence the error (no empty catch, no hiding the message) unless that is truly the right behaviour.
4. Call `mark_fix_attempted` with the issue number, a one-sentence summary and the files you changed.
5. Ask the user to repeat what they were doing in the app (name the screen and action from the
   brief), or exercise it yourself if you can. Then call `verify_fix` with `wait_seconds: 60`. Its
   `verdict` is one of:
   - `verified`: tell the user it is fixed and move to the next issue if they want.
   - `failed`: the error came back; read the newest occurrence with `get_issue` and try again.
   - `pending` or `not_triggered`: the flow has not run cleanly enough since the fix; ask the user to
     use it again (its `next` field says how many runs are left), then call `verify_fix` again.
6. If a problem is not worth fixing (expected behaviour, a test switch), call `ignore_issue` with a
   short reason after checking with the user.

Report at the end in plain words: what was broken, what you changed, and whether Lanthra confirmed it.
