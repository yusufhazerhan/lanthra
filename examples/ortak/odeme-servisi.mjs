#!/usr/bin/env node

// Sahte ödeme servisi (Küçük Dükkân, beş yığın ortak). docs/16-test-stratejisi.md
//
// POST /odeme?senaryo=normal|H3|H10|H11|Y3
//   gövde: { tutar, siparis, bildirim_adresi }
//   normal: onaylar, 1 sn sonra bildirim_adresi'ne { siparis, durum: 'odendi' } gönderir
//   H3: 10 sn bekler (istemci zaman aşımına düşer)
//   H10: bozuk JSON döner
//   H11: 500 döner
//   Y3: 2,5 sn geç yanıt verir
//
// Çalıştırma: node examples/ortak/odeme-servisi.mjs  (port: ODEME_PORT, varsayılan 4500)

import { randomUUID } from 'node:crypto';
import { createServer } from 'node:http';

const PORT = Number(process.env.ODEME_PORT ?? 4500);
const bekle = (ms) => new Promise((r) => setTimeout(r, ms));

async function govdeOku(istek) {
  const parcalar = [];
  for await (const p of istek) parcalar.push(p);
  return JSON.parse(Buffer.concat(parcalar).toString('utf8') || '{}');
}

function bildirimGonder(adres, siparis) {
  if (!adres) return;
  setTimeout(() => {
    fetch(adres, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ siparis, durum: 'odendi' }),
    }).catch((e) => console.error(`bildirim gönderilemedi: ${e.message}`));
  }, 1000);
}

const sunucu = createServer(async (istek, yanit) => {
  const url = new URL(istek.url, `http://${istek.headers.host}`);
  if (istek.method === 'GET' && url.pathname === '/saglik') {
    yanit.writeHead(200, { 'content-type': 'application/json' }).end('{"tamam":true}');
    return;
  }
  if (istek.method !== 'POST' || url.pathname !== '/odeme') {
    yanit.writeHead(404).end();
    return;
  }

  let govde;
  try {
    govde = await govdeOku(istek);
  } catch {
    yanit.writeHead(400, { 'content-type': 'application/json' }).end('{"hata":"geçersiz gövde"}');
    return;
  }

  const senaryo = url.searchParams.get('senaryo') ?? 'normal';
  console.log(`ödeme: sipariş ${govde.siparis}, tutar ${govde.tutar}, senaryo ${senaryo}`);

  switch (senaryo) {
    case 'H3':
      await bekle(10_000);
      break;
    case 'H10':
      yanit.writeHead(200, { 'content-type': 'application/json' }).end('{"durum":"onaylandi",');
      return;
    case 'H11':
      yanit.writeHead(500, { 'content-type': 'application/json' }).end('{"hata":"iç hata"}');
      return;
    case 'Y3':
      await bekle(2500);
      break;
  }

  if (yanit.destroyed) return;
  yanit
    .writeHead(200, { 'content-type': 'application/json' })
    .end(JSON.stringify({ durum: 'onaylandi', odeme_kimligi: randomUUID() }));
  bildirimGonder(govde.bildirim_adresi, govde.siparis);
});

sunucu.listen(PORT, '127.0.0.1', () => {
  console.log(`sahte ödeme servisi: http://127.0.0.1:${PORT}`);
});
