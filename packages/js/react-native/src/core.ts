// @lanthra/react-native core (docs/06): screens, touches, network calls and JS errors in a
// React Native app, linked to server traces with W3C traceparent. It speaks the browser
// package's event protocol (POST /ingest/browser), so the server treats a phone like a browser.
//
// Never captured, by design: text field values, keystrokes, screenshots, request/response
// bodies, anything from device storage. The package never throws into the app.

import { AppState, Platform } from 'react-native';

export type LanthraOptions = {
  /** Project id; matches the server's LANTHRA_PROJECT. */
  project: string;
  /**
   * Lanthra server. A phone cannot reach your computer's "localhost": use its LAN address
   * (`lanthra dev` prints it), or 10.0.2.2 on the Android emulator. Default http://localhost:4400
   */
  endpoint?: string;
  /** Hosts whose requests get a traceparent header (your API). Default: every http(s) request. */
  propagateTo?: (string | RegExp)[];
  /** Service name shown in Lanthra. Default "<project>-mobile". */
  service?: string;
  /** Public ingest key (lth_pub_…) for a server in server mode. Never a secret key. */
  key?: string;
  /** Environment name (yerel, canli, …). Must match what the server side reports. */
  env?: string;
  /** Head sampling: share of traces to keep (0–1, default 1). */
  sampleRate?: number;
  /** Deployed version (commit or build id); must match uploaded source maps. */
  release?: string;
  /** The app's own version, e.g. from app.json. */
  appVersion?: string;
};

type BaseEvent = { ts: number; route: string; path: string };
export type MobileEvent =
  | (BaseEvent & {
      type: 'action';
      trace_id: string;
      span_id: string;
      label: string;
      target: string;
      dur: number;
    })
  | (BaseEvent & {
      type: 'fetch';
      trace_id: string;
      span_id: string;
      parent_span_id?: string;
      method: string;
      url: string;
      status: number;
      dur: number;
      error?: string;
    })
  | (BaseEvent & {
      type: 'error';
      trace_id?: string;
      span_id?: string;
      name: string;
      message: string;
      stack?: string;
      handled: boolean;
    })
  | (BaseEvent & { type: 'route'; from: string })
  | (BaseEvent & { type: 'page'; trace_id: string; span_id: string; dur: number; ttfb: number });

// An open context network calls attach to: a touch or a screen opening. It ends 1.5 s after its
// last call, as in the browser package.
type Action = {
  kind: 'action' | 'load';
  calls: number;
  errored: boolean;
  trace: string;
  span: string;
  start: number;
  end: number;
  label: string;
  target: string;
  route: string;
  open: number;
  timer?: ReturnType<typeof setTimeout>;
};

const ACTION_IDLE_MS = 1500;
const FLUSH_MS = 2000;
// Offline the queue keeps the newest events up to this many; older ones are dropped.
const MAX_QUEUE = 500;

type Options = Required<Pick<LanthraOptions, 'project' | 'endpoint' | 'service'>> & {
  propagateTo?: (string | RegExp)[];
  key?: string;
  env?: string;
  sampleRate: number;
  release?: string;
  appVersion?: string;
};

let started = false;
let opts: Options;
let queue: MobileEvent[] = [];
let current: Action | null = null;
let session = '';
let user = '';
let screen = '';
let sending = false;
// The app's fetch before wrapping: Lanthra's own sends are not traced.
let rawFetch: typeof fetch | undefined;

function hex(bytes: number): string {
  const a = new Uint8Array(bytes);
  const c = (globalThis as { crypto?: { getRandomValues?: (a: Uint8Array) => void } }).crypto;
  if (c?.getRandomValues) c.getRandomValues(a);
  else for (let i = 0; i < bytes; i++) a[i] = Math.floor(Math.random() * 256); // ids, not secrets
  return Array.from(a, (b) => b.toString(16).padStart(2, '0')).join('');
}

const now = () => Date.now();

function sampled(trace: string | undefined): boolean {
  if (!trace || opts.sampleRate >= 1) return true;
  return Number.parseInt(trace.slice(-8), 16) / 0xffffffff < opts.sampleRate;
}

function push(e: MobileEvent) {
  if ('trace_id' in e && !sampled(e.trace_id)) return;
  if (queue.length >= MAX_QUEUE) queue.shift();
  queue.push(e);
}

function startAction(label: string, target: string) {
  finishAction();
  const t = now();
  current = {
    kind: 'action',
    calls: 0,
    errored: false,
    trace: hex(16),
    span: hex(8),
    start: t,
    end: t,
    label: label.slice(0, 80),
    target: target.slice(0, 64),
    route: screen,
    open: 0,
  };
  scheduleEnd();
}

// A screen opening groups the requests it makes into one run ("açılış").
function startLoad() {
  finishAction();
  const t = now();
  current = {
    kind: 'load',
    calls: 0,
    errored: false,
    trace: hex(16),
    span: hex(8),
    start: t,
    end: t,
    label: '',
    target: 'load',
    route: screen,
    open: 0,
  };
  scheduleEnd();
}

function scheduleEnd() {
  if (!current) return;
  if (current.timer) clearTimeout(current.timer);
  if (current.open === 0) current.timer = setTimeout(finishAction, ACTION_IDLE_MS);
}

function finishAction() {
  const a = current;
  if (!a) return;
  if (a.timer) clearTimeout(a.timer);
  current = null;
  const base = {
    trace_id: a.trace,
    span_id: a.span,
    ts: a.start,
    dur: Math.max(0, a.end - a.start),
    route: a.route,
    path: a.route,
  };
  if (a.kind === 'load') {
    if (a.calls > 0 || a.errored) push({ type: 'page', ttfb: 0, ...base });
    return;
  }
  // A touch with no network call and no error is scrolling or local UI, not a flow.
  if (a.calls === 0 && !a.errored) return;
  push({ type: 'action', label: a.label, target: a.target, ...base });
}

function shouldPropagate(url: URL): boolean {
  if (!opts.propagateTo) return url.protocol === 'http:' || url.protocol === 'https:';
  return opts.propagateTo.some((p) =>
    typeof p === 'string' ? url.origin === p || url.host === p : p.test(url.href),
  );
}

// Metro, Expo dev tools and the Lanthra server itself are not the app's flow.
function isIgnored(url: URL): boolean {
  if (url.href.startsWith(opts.endpoint)) return true;
  return (
    url.pathname.startsWith('/symbolicate') ||
    url.pathname.startsWith('/logs') ||
    url.pathname.startsWith('/message') ||
    url.pathname.endsWith('.bundle') ||
    url.hostname === 'exp.host'
  );
}

function wrapFetch() {
  const g = globalThis as { fetch?: typeof fetch };
  const original = g.fetch;
  if (!original) return;
  g.fetch = async function lanthraFetch(input: RequestInfo | URL, init?: RequestInit) {
    let url: URL;
    try {
      url = new URL(typeof input === 'string' || input instanceof URL ? String(input) : input.url);
    } catch {
      return original(input, init);
    }
    if (isIgnored(url)) return original(input, init);
    const action = current;
    const trace = action?.trace ?? hex(16);
    const span = hex(8);
    let method = 'GET';
    let nextInit = init;
    try {
      method = (
        init?.method || (typeof input === 'object' && 'method' in input ? input.method : 'GET')
      ).toUpperCase();
      if (shouldPropagate(url)) {
        const headers = new Headers(
          init?.headers ??
            (typeof input === 'object' && 'headers' in input ? input.headers : undefined),
        );
        headers.set('traceparent', `00-${trace}-${span}-${sampled(trace) ? '01' : '00'}`);
        nextInit = { ...init, headers };
      }
    } catch {
      nextInit = init; // never let tracing change the request
    }
    if (action) {
      action.calls++;
      action.open++;
      if (action.timer) clearTimeout(action.timer);
    }
    const start = now();
    const record = (status: number, error?: string) => {
      const end = now();
      push({
        type: 'fetch',
        trace_id: trace,
        span_id: span,
        parent_span_id: action?.span,
        method,
        url: url.href,
        status,
        dur: end - start,
        error,
        ts: start,
        route: action?.route ?? screen,
        path: action?.route ?? screen,
      });
      if (action) {
        action.open--;
        action.end = Math.max(action.end, end);
        if (current === action) scheduleEnd();
      }
    };
    try {
      const res = await original(input, nextInit);
      record(res.status);
      return res;
    } catch (e) {
      record(0, e instanceof Error ? e.name : 'Error');
      throw e;
    }
  };
}

// Errors already recorded: one error can reach more than one handler.
const seen = new WeakSet<object>();

function capture(err: unknown, handled: boolean) {
  try {
    if (err && typeof err === 'object') {
      if (seen.has(err)) return;
      seen.add(err);
    }
    if (current) current.errored = true;
    const e =
      err instanceof Error ? err : new Error(typeof err === 'string' ? err : 'Bilinmeyen hata');
    push({
      type: 'error',
      trace_id: current?.trace,
      span_id: current?.span,
      name: e.name,
      message: e.message,
      stack: e.stack?.slice(0, 16_000),
      handled,
      ts: now(),
      route: current?.route ?? screen,
      path: current?.route ?? screen,
    });
    flush(); // an error may be the last thing the app does
  } catch {
    /* never throw into the app */
  }
}

type ErrorUtilsT = {
  getGlobalHandler?: () => (e: unknown, fatal?: boolean) => void;
  setGlobalHandler?: (h: (e: unknown, fatal?: boolean) => void) => void;
};
type HermesT = {
  enablePromiseRejectionTracker?: (o: {
    allRejections: boolean;
    onUnhandled: (id: number, e: unknown) => void;
  }) => void;
};

function watchErrors() {
  const g = globalThis as { ErrorUtils?: ErrorUtilsT; HermesInternal?: HermesT; __DEV__?: boolean };
  const eu = g.ErrorUtils;
  const previous = eu?.getGlobalHandler?.();
  eu?.setGlobalHandler?.((e, fatal) => {
    capture(e, false);
    previous?.(e, fatal); // React Native's own red screen and crash still happen
  });
  g.HermesInternal?.enablePromiseRejectionTracker?.({
    allRejections: true,
    onUnhandled: (_id, e) => {
      capture(e, false);
      // Replacing the tracker removes React Native's development warning; keep it visible.
      if (g.__DEV__) console.warn('Possible unhandled promise rejection:', e);
    },
  });
  // On the web build the browser reports errors as events; Expo's web runtime has an ErrorUtils
  // too, but browser errors do not pass through it. capture() skips an error seen twice.
  const w = globalThis as {
    addEventListener?: (t: string, l: (ev: { error?: unknown; reason?: unknown }) => void) => void;
  };
  if (Platform.OS === 'web' && typeof w.addEventListener === 'function') {
    w.addEventListener('error', (ev) => {
      if (ev.error) capture(ev.error, false);
    });
    w.addEventListener('unhandledrejection', (ev) => capture(ev.reason, false));
  }
}

function flush() {
  if (queue.length === 0 || sending) return;
  const events = queue;
  queue = [];
  sending = true;
  const body = JSON.stringify({
    project: opts.project,
    env: opts.env,
    user: user || undefined,
    release: opts.release,
    sample_rate: opts.sampleRate < 1 ? opts.sampleRate : undefined,
    service: opts.service,
    session,
    sdk: '@lanthra/react-native',
    platform: Platform.OS,
    os_version: String(Platform.Version ?? ''),
    app_version: opts.appVersion,
    events,
  });
  const url = opts.key
    ? `${opts.endpoint}/ingest/browser/${encodeURIComponent(opts.key)}`
    : `${opts.endpoint}/ingest/browser`;
  const send = rawFetch ?? fetch;
  send(url, { method: 'POST', body, headers: { 'content-type': 'text/plain' } })
    .then((res) => {
      // 429 and 5xx: try again later; anything else (a bad key) would fail again, so drop.
      if (res.status === 429 || res.status >= 500) requeue(events);
    })
    .catch(() => requeue(events)) // offline or server down: keep for the next try
    .finally(() => {
      sending = false;
    });
}

function requeue(events: MobileEvent[]) {
  queue = events.concat(queue).slice(-MAX_QUEUE);
}

export const lanthra = {
  init(o: LanthraOptions) {
    if (started) return;
    try {
      started = true;
      opts = {
        project: o.project,
        endpoint: (o.endpoint ?? 'http://localhost:4400').replace(/\/$/, ''),
        propagateTo: o.propagateTo,
        service: o.service ?? `${o.project}-mobile`,
        key: o.key,
        env: o.env,
        release: o.release,
        appVersion: o.appVersion,
        sampleRate: o.sampleRate && o.sampleRate > 0 && o.sampleRate < 1 ? o.sampleRate : 1,
      };
      session = hex(8); // per app launch; nothing is read from or written to the device
      rawFetch = globalThis.fetch;
      wrapFetch();
      watchErrors();
      startLoad();
      setInterval(flush, FLUSH_MS);
      AppState.addEventListener('change', (state) => {
        if (state !== 'active') {
          finishAction();
          flush();
        }
      });
    } catch {
      /* never throw into the app */
    }
  },
  /** Tell Lanthra who is signed in (your own id, not an e-mail); the server keeps a salted hash. */
  setUser(id: string | null | undefined) {
    user = id ? String(id).slice(0, 256) : '';
  },
  /** The screen changed; route is a template such as "/urun/[id]" (adapters call this). */
  setScreen(route: string) {
    if (!started || !route || route === screen) return;
    try {
      push({ type: 'route', from: screen, ts: now(), route, path: route });
      screen = route;
      startLoad();
    } catch {
      /* never throw into the app */
    }
  },
  /** A touch on something the person can press (the provider calls this). */
  touched(label: string, target: string) {
    if (started) startAction(label || 'dokunuş', target);
  },
  /** Report a handled error explicitly. */
  captureError(err: unknown) {
    if (started) capture(err, true);
  },
  /** Send what is queued now (tests, or before the app closes). */
  flush() {
    if (started) flush();
  },
};
