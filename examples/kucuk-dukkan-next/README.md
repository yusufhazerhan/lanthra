# Küçük Dükkân (Next.js + Supabase)

A small shop ("Küçük Dükkân" is Turkish for "little shop") with known bugs you can switch on, for
trying Lanthra and testing `@lanthra/next`.

Lanthra is already set up here: `instrumentation.ts` records the server side and
`<LanthraBrowser />` in `app/layout.tsx` records the browser.

## Run it

You need Node.js 20.9+ and Docker (for the local Supabase). Once, from the repository root:

```
npm install
npm run build:js
```

Then, in this folder, start the database and create your settings file:

```
npm run db:start             # local Supabase, with tables and test data
cp .env.example .env.local   # then paste SUPABASE_SERVICE_ROLE_KEY from the db:start output
```

Start these three, each in its own terminal:

```
npx lanthra dev              # Lanthra, http://localhost:4400
npm run payment              # fake payment service, http://127.0.0.1:4500
npm run dev                  # the shop, http://localhost:3000
```

The test users are listed at the top of `supabase/seed.sql`. `npm run db:reset` restores the data; run
it once if you used this example before its tables had English names.

**Without Docker** you can still see one real problem: copy `.env.example` to `.env.local` without
changing it, run only `npx lanthra dev` and `npm run dev`, and open the shop. The product list
fails because the database cannot be reached, and Lanthra opens an issue for it.

## Break something

Turn a switch on, use the shop, then look at http://localhost:4400:

```
curl -X POST localhost:3000/api/switches -H "content-type: application/json" -d '{"H3":true}'
curl localhost:3000/api/switches      # which switches are on
```

To start with switches on, set `KD_SWITCHES=H1,Y2` in `.env.local`.

| Switch | Where | What breaks |
| --- | --- | --- |
| H1 | Product page | The product "Mystery box" has no description and the code does not expect that |
| H2 | Placing an order | The same order is written twice and the database refuses the second one |
| H3 | Payment | The payment service takes 10 seconds; the shop gives up after 3 |
| H4 | Placing an order | The order is sent as if nobody were signed in |
| H5 | "Add to cart" button | The browser code reads an undefined value |
| H6 | Payment | The setting with the payment service address is missing |
| H7 | Any page with data | The database refuses the connection |
| H8 | "My orders" page | An unhandled promise rejection in the browser |
| H9 | Cart | Removing an item calls an address that does not exist (404) |
| H10 | Payment | The payment service answers with broken JSON |
| H11 | Payment | The payment service answers with a 500 error |
| H12 | Payment notification | The order is not found and the code does not expect that |
| Y1 | "My orders" page | One query per order (N+1) |
| Y2 | Product list | A slow database query |
| Y3 | Payment | The payment service takes 2.5 seconds |
| Y4 | Product list | A very large response |
| Y6 | Product page | Long browser work on a click (poor INP) |
| Y7 | Home page | Late content pushes the page down (poor CLS) |

Y5 and Y8 are reserved names; turning them on changes nothing.

## Good to know

- With H2 and H11 the order stays in the `waiting` state. This is deliberate: it stands
  for the half-finished work real apps leave behind.
- Data is read on the server with `@supabase/supabase-js`, so a trace holds HTTP calls to Supabase.
  Lanthra shows them as data steps, such as `select products`.
- Sign-in uses a small users table and a signed cookie to keep the example simple. Use Supabase Auth
  in a real app.
- Row level security is on with no policies: the browser cannot reach the tables, only the server can.
