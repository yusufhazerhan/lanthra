# lanthra

See what broke in your app in plain words, hand the fix to your AI agent, and check it worked.

Most people never type these commands: tell your agent "Install Lanthra in this project" and it
runs them. They are here for when you want to.

```
npx lanthra init            # show what setup would change (changes nothing)
npx lanthra init --yes      # apply: packages, two hooks, agent tools
npx lanthra dev             # start the local server and panel at http://localhost:4400
npx lanthra doctor          # check the setup; every problem comes with a fix
npx lanthra init --undo     # put every file back as it was
npx lanthra sourcemaps upload --delete   # after a production build
```

Supports Next.js (App Router) and Node.js servers (Express, Fastify, Koa, NestJS, Hono). The server
binary for your platform comes as an optional dependency; no Docker needed.

Docs: https://github.com/yusufhazerhan/lanthra · License: Apache-2.0
