// Scenario runner for the example app (docs/16): turns a bug/slowness switch on, drives the
// requests that trigger it, and turns it off again. Test credentials come from the seed file's
// header comment; they are only ever sent to the local example app.
//
//   node scripts/senaryo.mjs Y1 [Y2 …] [--count 3] [--base http://localhost:3000] [--keep]

import { readFileSync } from 'node:fs';

const args = process.argv.slice(2);
const opt = (name, def) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 ? args[i + 1] : def;
};
const base = opt('base', 'http://localhost:3000').replace(/\/$/, '');
const count = Number(opt('count', '3'));
const keep = args.includes('--keep');
const switches = args
  .filter((a, i) => /^[HY]\d+$/i.test(a) && !args[i - 1]?.startsWith('--'))
  .map((a) => a.toUpperCase());
if (switches.length === 0) {
  console.error('Usage: node scripts/senaryo.mjs Y1 [Y2 …] [--count 3] [--base url] [--keep]');
  process.exit(2);
}

const seed = readFileSync(new URL('../supabase/seed.sql', import.meta.url), 'utf8');
const user = seed.match(/^--\s+(\S+@\S+)\s+\/\s+(\S+)/m);

let cookie = '';
async function call(method, path, body) {
  const r = await fetch(base + path, {
    method,
    headers: { 'content-type': 'application/json', ...(cookie ? { cookie } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const set = r.headers.getSetCookie?.() ?? [];
  if (set.length) cookie = set.map((c) => c.split(';')[0]).join('; ');
  await r.arrayBuffer();
  return r.status;
}

async function login() {
  if (!user) throw new Error('no test user in supabase/seed.sql');
  const s = await call('POST', '/api/giris', { eposta: user[1], parola: user[2] });
  if (s !== 200) throw new Error(`login failed: HTTP ${s}`);
}

// What each switch needs to be seen (docs/16 table: scenario per switch).
const drive = {
  Y1: async () => {
    await login();
    return call('GET', '/api/siparisler');
  },
  Y2: () => call('GET', '/api/urunler'),
  Y3: async () => {
    await login();
    await call('POST', '/api/sepet', { urun: 1, adet: 1 });
    return call('POST', '/api/siparis', { tekil_anahtar: crypto.randomUUID() });
  },
  Y4: () => call('GET', '/api/urunler'),
};

await call('POST', '/api/anahtarlar', Object.fromEntries(switches.map((s) => [s, true])));
try {
  for (const s of switches) {
    const run = drive[s] ?? (() => call('GET', '/'));
    for (let i = 0; i < count; i++) {
      const status = await run();
      console.log(`${s} #${i + 1}: HTTP ${status}`);
    }
  }
} finally {
  if (!keep)
    await call('POST', '/api/anahtarlar', Object.fromEntries(switches.map((s) => [s, false])));
}
