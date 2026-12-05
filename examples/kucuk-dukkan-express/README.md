# Küçük Dükkân (Express)

The example shop on Express 5 + Postgres with a plain-JavaScript page, for testing `@lanthra/node`.
It uses the same local Supabase database as `../kucuk-dukkan-next` (run `supabase start` there).

```
cp .env.example .env
npm run dev          # http://localhost:3100, Lanthra at http://localhost:4400
```

`npm run dev` starts the server with `node --import @lanthra/node/register`, which is all a Node.js
server needs. The page loads `@lanthra/browser` through an import map.

| Switch | What breaks |
| --- | --- |
| H1 | Product list reads a missing description (TypeError) |
| H2 | Adding to the cart without a product leaves a rejected promise |
| Y1 | Stock is read with one query per product (N+1) |

Turn switches on with `KD_ANAHTARLAR=H1,Y1` in `.env`, or at run time:
`curl -X POST localhost:3100/api/anahtarlar -H 'content-type: application/json' -d '{"Y1":true}'`.
