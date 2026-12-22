#!/usr/bin/env node

// Fake payment service shared by the Küçük Dükkân examples (docs/16).
//
// POST /payment?scenario=normal|H3|H10|H11|Y3
//   body: { total, order, notify_url }
//   normal: approves, then after 1 s sends { order, status: 'paid' } to notify_url
//   H3: waits 10 s (the client times out)
//   H10: returns broken JSON
//   H11: returns 500
//   Y3: answers 2.5 s late
//
// Run: node examples/shared/payment-service.mjs  (port: PAYMENT_PORT, default 4500)

import { randomUUID } from 'node:crypto';
import { createServer } from 'node:http';

const PORT = Number(process.env.PAYMENT_PORT ?? 4500);
const wait = (ms) => new Promise((r) => setTimeout(r, ms));

async function readBody(request) {
  const chunks = [];
  for await (const p of request) chunks.push(p);
  return JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}');
}

function sendNotification(address, order) {
  if (!address) return;
  setTimeout(() => {
    fetch(address, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ order, status: 'paid' }),
    }).catch((e) => console.error(`could not send the notification: ${e.message}`));
  }, 1000);
}

const server = createServer(async (request, response) => {
  const url = new URL(request.url, `http://${request.headers.host}`);
  if (request.method === 'GET' && url.pathname === '/health') {
    response.writeHead(200, { 'content-type': 'application/json' }).end('{"ok":true}');
    return;
  }
  if (request.method !== 'POST' || url.pathname !== '/payment') {
    response.writeHead(404).end();
    return;
  }

  let payload;
  try {
    payload = await readBody(request);
  } catch {
    response.writeHead(400, { 'content-type': 'application/json' }).end('{"error":"invalid body"}');
    return;
  }

  const scenario = url.searchParams.get('scenario') ?? 'normal';
  console.log(`payment: order ${payload.order}, total ${payload.total}, scenario ${scenario}`);

  switch (scenario) {
    case 'H3':
      await wait(10_000);
      break;
    case 'H10':
      response.writeHead(200, { 'content-type': 'application/json' }).end('{"status":"approved",');
      return;
    case 'H11':
      response
        .writeHead(500, { 'content-type': 'application/json' })
        .end('{"error":"internal error"}');
      return;
    case 'Y3':
      await wait(2500);
      break;
  }

  if (response.destroyed) return;
  response
    .writeHead(200, { 'content-type': 'application/json' })
    .end(JSON.stringify({ status: 'approved', payment_id: randomUUID() }));
  sendNotification(payload.notify_url, payload.order);
});

server.listen(PORT, '127.0.0.1', () => {
  console.log(`fake payment service: http://127.0.0.1:${PORT}`);
});
