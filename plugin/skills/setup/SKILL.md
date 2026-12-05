---
name: setup
description: Install and connect Lanthra in the current project so the user can see what broke in plain words. Use when the user asks to install, set up, add or connect Lanthra, or asks why Lanthra shows no data.
---

# Set up Lanthra

Lanthra records what happens when someone uses the app (clicks, screens, requests, database calls,
errors), shows problems in plain words at http://localhost:4400, and gives you tools to fix them.
The user may not know the terminal. Do the work yourself and explain in one or two plain sentences
at the end. Supported today: Next.js with the App Router (Supabase calls show up as data steps), Node.js
servers (Express, Fastify, Koa, NestJS, Hono) and React Native apps with Expo.

## Steps

1. **See the plan.** In the project folder run:

   ```
   npx lanthra@latest init
   ```

   It changes nothing; it prints every file it would touch and the packages it would install. If it
   says the project is not supported, stop and tell the user in one sentence what is missing.

2. **Apply it.** The user asked for Lanthra, so apply the plan:

   ```
   npx lanthra@latest init --yes
   ```

   Tell the user in one line what changed (for example: "Added Lanthra to instrumentation.ts and
   your root layout, and installed its packages"). If the output has a "Do by hand" line, make that
   edit yourself, keeping the user's existing code working.

3. **Start Lanthra** in the background (it keeps running; do not wait for it to exit):

   ```
   npx lanthra dev
   ```

4. **Restart the app's dev server** (`next dev`, or `npx expo start` for an Expo app) if it is
   running, so the app loads Lanthra. If it is not running, start it the way the project's
   package.json does. For a phone or emulator, set `EXPO_PUBLIC_LANTHRA_ENDPOINT` as the table
   init prints says (Android Emulator: `http://10.0.2.2:4400`); a real iPhone needs a Lanthra
   server in server mode, so tell the user that instead of opening the local one to the network.

5. **Check.** Run:

   ```
   npx lanthra doctor
   ```

   Fix every `[fail]` line using its "Fix:" hint, then run doctor again. A "No data yet" warning is
   expected until the app has been used once: open the app (or ask the user to click around once),
   then run doctor again.

6. **Tell the user** where to look: "Open http://localhost:4400. Use your app as usual; when
   something breaks it appears there in plain words, and you can send it back to me to fix."
   Mention that the Lanthra tools for you become available after the agent restarts (the project
   `.mcp.json` now registers them).

## If something goes wrong

- Undo everything init did: `npx lanthra init --undo` (restores each file exactly).
- Server binary missing: `npm install --include=optional`, then `npx lanthra dev` again.
- The panel shows a different project: stop the other Lanthra server and run `npx lanthra dev`
  from this folder.
