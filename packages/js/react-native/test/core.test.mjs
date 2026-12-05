// @lanthra/react-native against a stand-in react-native module: what the phone sends, how a touch
// and its request share a trace, errors, and the offline queue. Runs on the built dist/.
import assert from 'node:assert/strict';
import { cpSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { mock, test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist');

// A folder with the built package and a fake react-native next to it.
function sandbox() {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-rn-'));
  cpSync(dist, join(dir, 'pkg'), { recursive: true });
  const rn = join(dir, 'node_modules', 'react-native');
  mkdirSync(rn, { recursive: true });
  writeFileSync(
    join(rn, 'package.json'),
    '{"name":"react-native","type":"module","main":"index.js"}',
  );
  writeFileSync(
    join(rn, 'index.js'),
    `export const Platform = { OS: 'android', Version: 34 };
     export const appState = { listeners: [] };
     export const AppState = { addEventListener(_t, l) { appState.listeners.push(l); return { remove() {} }; } };
     export const View = 'View';`,
  );
  return dir;
}

test('touch, request, screen and error reach the server as one trace; offline events wait', async () => {
  mock.timers.enable({ apis: ['setInterval', 'setTimeout'] });
  const sent = [];
  let online = true;
  const appCalls = [];
  globalThis.fetch = async (input, init) => {
    const url = String(input);
    if (url.includes('/ingest/browser')) {
      if (!online) throw new TypeError('Network request failed');
      sent.push({ url, body: JSON.parse(init.body) });
      return new Response(null, { status: 204 });
    }
    appCalls.push({ url, headers: new Headers(init?.headers) });
    return new Response('{}', { status: url.includes('bozuk') ? 500 : 200 });
  };
  let previousHandlerCalled = false;
  let handler;
  globalThis.ErrorUtils = {
    getGlobalHandler: () => () => {
      previousHandlerCalled = true;
    },
    setGlobalHandler: (h) => {
      handler = h;
    },
  };

  const dir = sandbox();
  const { lanthra } = await import(pathToFileURL(join(dir, 'pkg', 'core.js')).href);
  lanthra.init({
    project: 'dukkan',
    endpoint: 'http://192.168.1.20:4400/',
    key: 'lth_pub_abc',
    appVersion: '1.2.0',
  });
  lanthra.setScreen('/urun/[id]');
  lanthra.touched('Sepete ekle', 'touch:Pressable');
  await fetch('http://192.168.1.20:3000/api/sepet', { method: 'post' });
  mock.timers.tick(1600); // the touch ends 1.5 s after its last request
  mock.timers.tick(2000); // flush
  await new Promise((r) => setImmediate(r));

  assert.equal(sent.length, 1);
  const { url, body } = sent[0];
  assert.equal(url, 'http://192.168.1.20:4400/ingest/browser/lth_pub_abc');
  assert.equal(body.sdk, '@lanthra/react-native');
  assert.equal(body.platform, 'android');
  assert.equal(body.os_version, '34');
  assert.equal(body.app_version, '1.2.0');
  assert.equal(body.service, 'dukkan-mobile');
  const action = body.events.find((e) => e.type === 'action');
  const call = body.events.find((e) => e.type === 'fetch');
  assert.ok(body.events.some((e) => e.type === 'route' && e.route === '/urun/[id]'));
  assert.equal(action.label, 'Sepete ekle');
  assert.equal(action.route, '/urun/[id]');
  assert.equal(call.method, 'POST');
  assert.equal(call.trace_id, action.trace_id, 'the request belongs to the touch');
  assert.equal(call.parent_span_id, action.span_id);
  const tp = appCalls[0].headers.get('traceparent');
  assert.equal(
    tp,
    `00-${action.trace_id}-${call.span_id}-01`,
    'the server continues the same trace',
  );

  // A crash while offline is recorded, React Native's own handler still runs, and the error
  // waits in the queue until the phone is back.
  online = false;
  handler(new TypeError("Cannot read property 'fiyat' of null"), true);
  assert.ok(previousHandlerCalled);
  await new Promise((r) => setImmediate(r));
  mock.timers.tick(2000);
  await new Promise((r) => setImmediate(r));
  const before = sent.length;
  online = true;
  mock.timers.tick(2000);
  await new Promise((r) => setImmediate(r));
  const errors = sent.slice(before).flatMap((s) => s.body.events.filter((e) => e.type === 'error'));
  assert.equal(errors.length, 1);
  assert.equal(errors[0].name, 'TypeError');
  assert.equal(errors[0].handled, false);

  // Lanthra's own sends are never traced, and a failing request is still the app's result.
  assert.ok(appCalls.every((c) => !c.url.includes('/ingest/')));
  const res = await fetch('http://192.168.1.20:3000/api/bozuk');
  assert.equal(res.status, 500);
  mock.timers.reset();
});

test('a touch is named by its label or text, never by a text field value', async () => {
  const { describeTouch } = await import(pathToFileURL(join(dist, 'touch.js')).href);
  const text = (children) => ({ elementType: 'RCTText', memoizedProps: { children } });
  const pressable = (props, child) => {
    const f = { elementType: { displayName: 'Pressable' }, memoizedProps: props, child };
    if (child) child.return = f;
    return f;
  };
  const leafOf = (f) => {
    const leaf = { elementType: 'RCTView', memoizedProps: {}, return: f };
    return { _targetInst: leaf };
  };

  const buy = pressable({ onPress() {} }, text(['Sepete ', 'ekle']));
  assert.deepEqual(describeTouch(leafOf(buy)), { label: 'Sepete ekle', target: 'touch:Pressable' });

  // <Text> and the element it renders both hold the words (React Native Web): named once.
  const inner = text('Sepete ekle');
  const outer = {
    elementType: { displayName: 'Text' },
    memoizedProps: { children: 'Sepete ekle' },
    child: inner,
  };
  assert.equal(describeTouch(leafOf(pressable({ onPress() {} }, outer))).label, 'Sepete ekle');

  const labelled = pressable({ onPress() {}, accessibilityLabel: 'Sil' }, text('X'));
  assert.equal(describeTouch(leafOf(labelled)).label, 'Sil');

  const explicit = pressable({ lanthra: 'Ödeme', onPress() {} }, text('Devam'));
  assert.equal(describeTouch(leafOf(explicit)).label, 'Ödeme');

  const field = {
    elementType: { displayName: 'TextInput' },
    memoizedProps: { value: 'kart 4111', onChangeText() {} },
  };
  assert.deepEqual(describeTouch(leafOf(field)), { label: 'TextInput', target: 'touch:TextInput' });

  const scroll = { elementType: 'RCTScrollView', memoizedProps: {} };
  assert.equal(describeTouch(leafOf(scroll)), null, 'scrolling is not an action');
  assert.equal(describeTouch({}), null);
  assert.equal(describeTouch(null), null);
});
