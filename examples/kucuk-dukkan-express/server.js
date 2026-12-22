// Küçük Dükkân on Express 5 (F10.A7): the same shop as the Next.js example, for plain Node servers.
// Switches (KD_SWITCHES or POST /api/switches) turn on known problems:
//   H1  reading a field of a product that has none (TypeError)
//   H2  adding to the cart without a product id (unhandled promise rejection)
//   Y1  stock read with one query per product (N+1)
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { lanthraErrorHandler } from '@lanthra/node';
import express from 'express';
import pg from 'pg';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
const db = new pg.Pool({ connectionString: process.env.DATABASE_URL, max: 5 });
const on = new Set(
  (process.env.KD_SWITCHES ?? '')
    .split(',')
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean),
);
const carts = new Map(); // session id → [{ product, quantity }]

const app = express();
app.use(express.json());
app.use(express.static(join(here, 'public')));
// The browser package, served as a module for the page's import map.
app.get('/lanthra-browser.js', (_req, res) => res.sendFile(require.resolve('@lanthra/browser')));

app.get('/api/switches', (_req, res) => res.json([...on].sort()));
app.post('/api/switches', (req, res) => {
  for (const [k, v] of Object.entries(req.body ?? {})) {
    if (v) on.add(k.toUpperCase());
    else on.delete(k.toUpperCase());
  }
  res.json([...on].sort());
});

// S1: product list.
app.get('/api/products', async (_req, res) => {
  const { rows } = await db.query(
    'select id, name, price, image, description from products order by id',
  );
  if (on.has('Y1')) {
    for (const u of rows) {
      const s = await db.query('select stock from products where id = $1', [u.id]);
      u.stock = s.rows[0]?.stock ?? 0;
    }
  }
  if (on.has('H1')) {
    // H1: assumes every product has a description.
    for (const u of rows) u.summary = u.description.slice(0, 20);
  }
  res.json(rows);
});

// S2: one product.
app.get('/api/products/:id', async (req, res) => {
  const { rows } = await db.query('select * from products where id = $1', [Number(req.params.id)]);
  if (rows.length === 0) return res.status(404).json({ error: 'No such product' });
  res.json(rows[0]);
});

// S3: add to cart.
app.post('/api/cart', async (req, res) => {
  const session = req.get('x-session') ?? 'guest';
  const { product, quantity = 1 } = req.body ?? {};
  if (on.has('H2') && !product) {
    // H2: a promise nobody awaits rejects; the request itself still answers.
    Promise.reject(new Error('No product was given to add to the cart'));
  }
  if (!product) return res.status(400).json({ error: 'A product is required' });
  const { rows } = await db.query('select id, stock from products where id = $1', [
    Number(product),
  ]);
  if (rows.length === 0) return res.status(404).json({ error: 'No such product' });
  const cart = carts.get(session) ?? [];
  cart.push({ product: rows[0].id, quantity });
  carts.set(session, cart);
  res.status(201).json(cart);
});

app.use(lanthraErrorHandler());
app.use((err, _req, res, _next) => {
  res.status(500).json({ error: 'Server error', details: err.message });
});

const port = Number(process.env.PORT ?? 3100);
app.listen(port, '127.0.0.1', () => console.log(`Küçük Dükkân (Express) http://localhost:${port}`));
