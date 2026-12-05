# @lanthra/node

Lanthra for Node.js servers: incoming requests with their route, outgoing fetch/http calls,
Postgres queries and errors.

```
node --import @lanthra/node/register server.js
```

Express: add `app.use(lanthraErrorHandler())` after your routes to record errors you pass to
`next(err)`. `npx lanthra init` updates your `dev`/`start` scripts for you. License: Apache-2.0
