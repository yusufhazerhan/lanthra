// @lanthra/next (F2): server side. In instrumentation.ts:
//
//   import { registerLanthra } from '@lanthra/next';
//   export async function register() { await registerLanthra(); }
//
// Uses @vercel/otel for both the Node and Edge runtimes. docs/06 §2 planned @opentelemetry/sdk-node
// for Node; F0.7 showed @vercel/otel already accepts incoming traceparent and records Next's
// fetch spans, so one path is used until a gap shows up.
import { registerOTel } from '@vercel/otel';

export type LanthraNextOptions = {
  /** Project id. Default: LANTHRA_PROJECT, else package.json name. */
  project?: string;
  /** Service name. Default: LANTHRA_SERVICE, else "<project>-next". */
  service?: string;
  /** Lanthra server. Default: LANTHRA_ENDPOINT, else http://localhost:4400 */
  endpoint?: string;
  /** Secret ingest key (lth_sec_…) for a server-mode Lanthra. Default: LANTHRA_KEY. */
  key?: string;
  /**
   * Head sampling: keep this share of traces (0–1). Default: LANTHRA_SAMPLE_RATE, else 1 (all).
   * Only for very high traffic: a dropped trace is gone even if it failed. Lanthra scales counts
   * back up and marks them estimated. The browser must use the same rate
   * (NEXT_PUBLIC_LANTHRA_SAMPLE_RATE) so a click and its request are kept or dropped together.
   */
  sampleRate?: number;
  /**
   * Deployed version, used to pick uploaded source maps and to say since which release a problem
   * exists. Default: LANTHRA_RELEASE, else the host's commit (VERCEL_GIT_COMMIT_SHA,
   * RAILWAY_GIT_COMMIT_SHA, DOKPLOY_COMMIT_HASH), else the local git commit.
   */
  release?: string;
};

const PKG_VERSION = '0.1.0';

/** Parses a sampling rate; anything outside (0, 1) means "keep everything". */
export function sampleRate(v: unknown): number {
  const n = typeof v === 'number' ? v : Number.parseFloat(String(v ?? ''));
  return Number.isFinite(n) && n > 0 && n < 1 ? n : 1;
}

export async function registerLanthra(o: LanthraNextOptions = {}): Promise<void> {
  if (process.env.LANTHRA_DISABLED === '1') return;
  // Once per process. Next's dev server re-runs register() when instrumentation.ts or this
  // package reloads; registering OpenTelemetry twice silently breaks fetch tracing (F8 finding).
  const g = globalThis as { __lanthraRegistered?: boolean };
  if (g.__lanthraRegistered) return;
  g.__lanthraRegistered = true;

  const node = process.env.NEXT_RUNTIME === 'nodejs' ? await import('./node.js') : undefined;
  const endpoint = (o.endpoint ?? process.env.LANTHRA_ENDPOINT ?? 'http://localhost:4400').replace(
    /\/$/,
    '',
  );
  const project = o.project ?? process.env.LANTHRA_PROJECT ?? node?.packageName() ?? 'varsayilan';
  const service = o.service ?? process.env.LANTHRA_SERVICE ?? `${project}-next`;
  const env =
    process.env.LANTHRA_ENV ?? (process.env.NODE_ENV === 'production' ? 'canli' : 'yerel');

  // Exporter target: OTEL_* variables win if the user set them, else the Lanthra server.
  process.env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT ??= `${endpoint}/v1/traces`;
  process.env.OTEL_EXPORTER_OTLP_PROTOCOL ??= 'http/protobuf';
  // Server mode: the secret ingest key names the project; it never goes into a file.
  const key = o.key ?? process.env.LANTHRA_KEY;
  if (key && !process.env.OTEL_EXPORTER_OTLP_HEADERS?.includes('x-lanthra-key')) {
    const extra = `x-lanthra-key=${encodeURIComponent(key)}`;
    const cur = process.env.OTEL_EXPORTER_OTLP_HEADERS;
    process.env.OTEL_EXPORTER_OTLP_HEADERS = cur ? `${cur},${extra}` : extra;
  }

  // Head sampling decided by trace id, and parent-based so the browser's choice is respected.
  const rate = sampleRate(o.sampleRate ?? process.env.LANTHRA_SAMPLE_RATE);
  // The deployed commit as the host reports it (Vercel, Railway, Dokploy), unless set explicitly.
  const release =
    o.release ??
    process.env.LANTHRA_RELEASE ??
    process.env.VERCEL_GIT_COMMIT_SHA ??
    process.env.RAILWAY_GIT_COMMIT_SHA ??
    process.env.DOKPLOY_COMMIT_HASH;
  if (rate < 1) {
    process.env.OTEL_TRACES_SAMPLER ??= 'parentbased_traceidratio';
    process.env.OTEL_TRACES_SAMPLER_ARG ??= String(rate);
  }

  registerOTel({
    serviceName: service,
    attributes: {
      ...(rate < 1 ? { 'lanthra.sample_rate': String(rate) } : {}),
      ...(release ? { 'lanthra.release': release } : {}),
      'lanthra.project': project,
      'lanthra.env': env,
      'lanthra.stack': 'next',
      'lanthra.pkg.version': PKG_VERSION,
      ...(node?.gitInfo() ?? {}),
    },
  });
}
