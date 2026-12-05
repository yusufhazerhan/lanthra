// @lanthra/browser (F2): user actions, route changes, network calls and errors in the browser,
// linked to server traces with W3C traceparent. docs/06-paketler-ve-kurulum.md §3.
//
// Never captured, by design: input values, keystrokes, DOM snapshots, request/response bodies.

export type LanthraOptions = {
  /** Project id; matches the server's LANTHRA_PROJECT. */
  project: string;
  /** Lanthra server. Default http://localhost:4400 */
  endpoint?: string;
  /** Extra origins (besides this page's) whose requests get a traceparent header. */
  propagateTo?: (string | RegExp)[];
  /** Current route template, e.g. "/urun/[id]". Framework adapters set this. */
  route?: () => string;
  /** Service name shown in Lanthra. Default "<project>-browser". */
  service?: string;
  /**
   * Public ingest key (lth_pub_…) for a Lanthra server in server mode. It is not secret: it only
   * allows sending browser events for its project. Not needed locally.
   */
  key?: string;
  /** Environment name (yerel, canli, …). Must match what the server side reports. */
  env?: string;
  /** Head sampling: share of traces to keep (0–1, default 1). Use the server's rate. */
  sampleRate?: number;
  /** Deployed version (commit); must match the server's release for source maps. */
  release?: string;
};

type BaseEvent = { ts: number; route: string; path: string };
export type BrowserEvent =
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

// An open context that network calls attach to: a user action (click, submit) or a screen
// load (first page load or a client-side route change). It ends 1.5 s after its last call.
type Action = {
  kind: 'action' | 'load';
  ttfb: number;
  calls: number;
  errored: boolean;
  trace: string;
  span: string;
  start: number;
  end: number;
  label: string;
  target: string;
  route: string;
  path: string;
  open: number;
  timer?: ReturnType<typeof setTimeout>;
};

const ACTION_IDLE_MS = 1500; // an action ends 1.5 s after its last network call finishes
const FLUSH_MS = 2000;
const MAX_QUEUE = 500;

let started = false;
let opts: Required<Omit<LanthraOptions, 'route' | 'key' | 'env' | 'sampleRate' | 'release'>> & {
  route?: () => string;
  key?: string;
  env?: string;
  sampleRate: number;
  release?: string;
};

/**
 * Whether a trace is kept under head sampling. Decided from the trace id, so the click, its
 * requests and the server (which follows the traceparent flag) all agree.
 */
function sampled(trace: string | undefined): boolean {
  if (!trace || opts.sampleRate >= 1) return true;
  return Number.parseInt(trace.slice(-8), 16) / 0xffffffff < opts.sampleRate;
}
let queue: BrowserEvent[] = [];
let current: Action | null = null;
let session = '';
// The app's own user id, if it calls lanthra.setUser. The server stores only a salted hash.
let user = '';
let lastRoute = '';

function hex(bytes: number): string {
  const a = new Uint8Array(bytes);
  crypto.getRandomValues(a);
  return Array.from(a, (b) => b.toString(16).padStart(2, '0')).join('');
}

function now(): number {
  return performance.timeOrigin + performance.now();
}

function route(): string {
  try {
    return opts.route?.() || location.pathname;
  } catch {
    return location.pathname;
  }
}

function push(e: BrowserEvent) {
  if ('trace_id' in e && !sampled(e.trace_id)) return; // dropped by head sampling
  if (queue.length >= MAX_QUEUE) queue.shift(); // bounded; never grow without limit
  queue.push(e);
}

/** Label for an element: data-lanthra → accessible name → visible text (trimmed). */
function labelOf(el: Element): string {
  const explicit = el.closest('[data-lanthra]')?.getAttribute('data-lanthra');
  if (explicit) return explicit.slice(0, 80);
  const aria = el.getAttribute('aria-label') || el.getAttribute('title');
  if (aria) return aria.trim().slice(0, 80);
  if (el instanceof HTMLInputElement) {
    // Never the value of a text field; only buttons expose their caption.
    return ['submit', 'button'].includes(el.type) ? (el.value || el.type).slice(0, 80) : el.type;
  }
  return (el.textContent || el.tagName.toLowerCase()).replace(/\s+/g, ' ').trim().slice(0, 80);
}

function targetOf(el: Element): string {
  const tag = el.tagName.toLowerCase();
  const role = el.getAttribute('role');
  return role ? `${tag}[role=${role}]` : tag;
}

function startAction(el: Element, kind: 'click' | 'submit') {
  finishAction();
  const t = now();
  current = {
    kind: 'action',
    ttfb: 0,
    calls: 0,
    errored: false,
    trace: hex(16),
    span: hex(8),
    start: t,
    end: t,
    label: labelOf(el),
    target: `${kind}:${targetOf(el)}`,
    route: route(),
    path: location.pathname,
    open: 0,
  };
  scheduleActionEnd();
}

// A screen load groups the requests a screen makes while it opens into one run, so a screen
// that calls three APIs is one "açılış" flow instead of three separate traces.
function startLoad(initial: boolean) {
  finishAction();
  const nav = initial
    ? (performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined)
    : undefined;
  const t = initial ? performance.timeOrigin : now();
  current = {
    kind: 'load',
    ttfb: nav?.responseStart ?? 0,
    calls: 0,
    errored: false,
    trace: hex(16),
    span: hex(8),
    start: t,
    end: now(),
    label: '',
    target: 'load',
    route: route(),
    path: location.pathname,
    open: 0,
  };
  scheduleActionEnd();
}

function scheduleActionEnd() {
  if (!current) return;
  if (current.timer) clearTimeout(current.timer);
  if (current.open === 0) current.timer = setTimeout(finishAction, ACTION_IDLE_MS);
}

function finishAction() {
  const a = current;
  if (!a) return;
  if (a.timer) clearTimeout(a.timer);
  current = null;
  if (a.kind === 'load') {
    push({
      type: 'page',
      trace_id: a.trace,
      span_id: a.span,
      dur: Math.max(0, a.end - a.start),
      ttfb: a.ttfb,
      ts: a.start,
      route: a.route,
      path: a.path,
    });
    return;
  }
  // A click with no network call and no error is navigation or local UI, not a flow.
  if (a.calls === 0 && !a.errored) return;
  push({
    type: 'action',
    trace_id: a.trace,
    span_id: a.span,
    label: a.label,
    target: a.target,
    ts: a.start,
    dur: Math.max(0, a.end - a.start),
    route: a.route,
    path: a.path,
  });
}

function shouldPropagate(url: URL): boolean {
  if (url.origin === location.origin) return true;
  return opts.propagateTo.some((p) =>
    typeof p === 'string' ? url.origin === p : p.test(url.href),
  );
}

// Framework dev-tooling requests (Next.js error overlay, HMR) are not the user's flow.
const IGNORED_PATHS = ['/__nextjs', '/_next/', '/__webpack', '/@vite/', '/__vite'];

function isIgnored(url: URL): boolean {
  if (url.href.startsWith(opts.endpoint)) return true;
  // Next.js App Router fetches the next screen's RSC payload on navigation; that is the
  // navigation itself, not an API call of the action.
  if (url.searchParams.has('_rsc')) return true;
  return url.origin === location.origin && IGNORED_PATHS.some((p) => url.pathname.startsWith(p));
}

function wrapFetch() {
  const original = window.fetch;
  window.fetch = async function lanthraFetch(input: RequestInfo | URL, init?: RequestInit) {
    let url: URL;
    try {
      url = new URL(input instanceof Request ? input.url : String(input), location.href);
    } catch {
      return original.call(this, input, init);
    }
    if (isIgnored(url)) return original.call(this, input, init);

    const action = current;
    const trace = action?.trace ?? hex(16);
    const span = hex(8);
    const method = (
      init?.method || (input instanceof Request ? input.method : 'GET')
    ).toUpperCase();
    let nextInit = init;
    if (shouldPropagate(url)) {
      const headers = new Headers(
        init?.headers ?? (input instanceof Request ? input.headers : undefined),
      );
      headers.set('traceparent', `00-${trace}-${span}-${sampled(trace) ? '01' : '00'}`);
      nextInit = { ...init, headers };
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
        route: action?.route ?? route(),
        path: location.pathname,
      });
      if (action) {
        action.open--;
        action.end = Math.max(action.end, end);
        if (current === action) scheduleActionEnd();
      }
    };
    try {
      const res = await original.call(this, input, nextInit);
      record(res.status);
      return res;
    } catch (e) {
      record(0, e instanceof Error ? e.name : 'Error');
      throw e;
    }
  };
}

function captureError(err: unknown, handled: boolean) {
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
    route: current?.route ?? route(),
    path: location.pathname,
  });
}

function watchRoutes() {
  const check = () => routeTo(route());
  for (const m of ['pushState', 'replaceState'] as const) {
    const orig = history[m];
    history[m] = function (this: History, ...args: Parameters<History['pushState']>) {
      const out = orig.apply(this, args);
      queueMicrotask(check);
      return out;
    };
  }
  addEventListener('popstate', check);
  return check;
}

function routeTo(r: string) {
  if (r === lastRoute) return;
  push({ type: 'route', from: lastRoute, ts: now(), route: r, path: location.pathname });
  lastRoute = r;
  startLoad(false);
}

function flush(beacon = false) {
  if (queue.length === 0) return;
  const events = queue;
  queue = [];
  const body = JSON.stringify({
    project: opts.project,
    env: opts.env,
    user: user || undefined,
    release: opts.release,
    sample_rate: opts.sampleRate < 1 ? opts.sampleRate : undefined,
    service: opts.service,
    session,
    user_agent: navigator.userAgent,
    events,
  });
  // text/plain keeps this a "simple" CORS request: no preflight, works with sendBeacon.
  // sendBeacon cannot set headers, so the key travels in the path.
  const url = opts.key
    ? `${opts.endpoint}/ingest/browser/${encodeURIComponent(opts.key)}`
    : `${opts.endpoint}/ingest/browser`;
  if (beacon && navigator.sendBeacon?.(url, new Blob([body], { type: 'text/plain' }))) return;
  fetch(url, {
    method: 'POST',
    body,
    headers: { 'content-type': 'text/plain' },
    keepalive: true,
  }).catch(() => {
    // Lanthra server not running: drop silently; the app must never be affected.
  });
}

function sessionId(): string {
  try {
    const k = 'lanthra.session';
    const v = sessionStorage.getItem(k) || hex(8);
    sessionStorage.setItem(k, v);
    return v;
  } catch {
    return hex(8);
  }
}

export const lanthra = {
  /**
   * Tell Lanthra who is signed in, so it can count affected users and delete one user's data
   * on request. Pass your own id (not an e-mail); the server keeps only a salted hash.
   */
  setUser(id: string | null | undefined) {
    user = id ? String(id).slice(0, 256) : '';
  },
  init(o: LanthraOptions) {
    if (started || typeof window === 'undefined') return;
    started = true;
    opts = {
      project: o.project,
      endpoint: (o.endpoint ?? 'http://localhost:4400').replace(/\/$/, ''),
      propagateTo: o.propagateTo ?? [],
      service: o.service ?? `${o.project}-browser`,
      route: o.route,
      key: o.key,
      env: o.env,
      release: o.release,
      sampleRate: o.sampleRate && o.sampleRate > 0 && o.sampleRate < 1 ? o.sampleRate : 1,
    };
    session = sessionId();
    lastRoute = route();

    addEventListener(
      'click',
      (ev) => {
        const el = (ev.target as Element | null)?.closest(
          'button, a, [role=button], input[type=submit], input[type=button], [data-lanthra]',
        );
        if (el) startAction(el, 'click');
      },
      { capture: true },
    );
    addEventListener(
      'submit',
      (ev) => {
        const form = ev.target as HTMLFormElement;
        const btn = (ev as SubmitEvent).submitter ?? form;
        startAction(btn, 'submit');
      },
      { capture: true },
    );
    addEventListener('error', (ev) => {
      if (ev.error) captureError(ev.error, false);
    });
    addEventListener('unhandledrejection', (ev) => captureError(ev.reason, false));
    wrapFetch();
    const checkRoute = watchRoutes();
    startLoad(true);

    setInterval(() => {
      checkRoute();
      flush();
    }, FLUSH_MS);
    addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden') {
        finishAction();
        flush(true);
      }
    });
  },
  /** Report a handled error explicitly. */
  captureError(err: unknown) {
    if (started) captureError(err, true);
  },
  /** Tell the SDK the route template changed (framework adapters). */
  routeChanged() {
    if (started) routeTo(route());
  },
};

export default lanthra;
