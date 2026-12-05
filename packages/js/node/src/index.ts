// @lanthra/node (F10.A): Lanthra for plain Node.js servers (Express, Fastify, http).
//
//   node --import @lanthra/node/register server.js      (ESM or CommonJS app)
//
// Records incoming requests with their route template, outgoing fetch/http calls, Postgres queries
// and errors, and sends them to the Lanthra server. Never throws into the app.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { type Span, SpanStatusCode, trace } from '@opentelemetry/api';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-proto';
import { ExpressInstrumentation } from '@opentelemetry/instrumentation-express';
import { HttpInstrumentation } from '@opentelemetry/instrumentation-http';
import { PgInstrumentation } from '@opentelemetry/instrumentation-pg';
import { UndiciInstrumentation } from '@opentelemetry/instrumentation-undici';
import { resourceFromAttributes } from '@opentelemetry/resources';
import { NodeSDK } from '@opentelemetry/sdk-node';
import {
  AlwaysOnSampler,
  ParentBasedSampler,
  TraceIdRatioBasedSampler,
} from '@opentelemetry/sdk-trace';

export type LanthraNodeOptions = {
  /** Project id. Default: LANTHRA_PROJECT, else lanthra.config.json, else package.json name. */
  project?: string;
  /** Service name. Default: LANTHRA_SERVICE, else "<project>-node". */
  service?: string;
  /** Lanthra server. Default: LANTHRA_ENDPOINT, else lanthra.config.json, else http://localhost:4400 */
  endpoint?: string;
  /** Secret ingest key for a server-mode Lanthra. Default: LANTHRA_KEY. */
  key?: string;
  /** Head sampling share (0–1). Default: LANTHRA_SAMPLE_RATE, else 1. */
  sampleRate?: number;
  /** Deployed version. Default: LANTHRA_RELEASE, else RAILWAY_GIT_COMMIT_SHA or DOKPLOY_COMMIT_HASH. */
  release?: string;
};

const PKG_VERSION = '0.1.0';
const TRACER = 'lanthra';

/** lanthra.config.json, written by `lanthra init`: the project name and server the agent uses. */
function config(): { project?: string; endpoint?: string } {
  try {
    const c = JSON.parse(readFileSync(join(process.cwd(), 'lanthra.config.json'), 'utf8'));
    return {
      project: typeof c.project === 'string' ? c.project : undefined,
      endpoint: typeof c.endpoint === 'string' ? c.endpoint : undefined,
    };
  } catch {
    return {};
  }
}

function packageName(): string | undefined {
  try {
    const pkg = JSON.parse(readFileSync(join(process.cwd(), 'package.json'), 'utf8'));
    return typeof pkg.name === 'string' ? pkg.name : undefined;
  } catch {
    return undefined;
  }
}

function gitInfo(): Record<string, string> {
  const out: Record<string, string> = {
    'lanthra.app_root': process.cwd(),
    'lanthra.repo_root': process.cwd(),
  };
  const run = (args: string[]) =>
    execFileSync('git', args, {
      cwd: process.cwd(),
      encoding: 'utf8',
      timeout: 2000,
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim();
  try {
    out['lanthra.repo_root'] = run(['rev-parse', '--show-toplevel']);
    out['lanthra.commit'] = run(['rev-parse', 'HEAD']);
    out['lanthra.dirty'] = String(run(['status', '--porcelain']).length > 0);
  } catch {
    /* not a git repo */
  }
  return out;
}

function rate(v: unknown): number {
  const n = typeof v === 'number' ? v : Number.parseFloat(String(v ?? ''));
  return Number.isFinite(n) && n > 0 && n < 1 ? n : 1;
}

let sdk: NodeSDK | undefined;

/** Starts tracing once per process. Called by `@lanthra/node/register`. */
export function startLanthra(o: LanthraNodeOptions = {}): void {
  if (sdk || process.env.LANTHRA_DISABLED === '1') return;
  try {
    // The config file comes before package.json: init names the project there (and in the
    // agent's MCP address), and a scoped name like "@demo/api" is not that name.
    const file = config();
    const endpoint = (
      o.endpoint ??
      process.env.LANTHRA_ENDPOINT ??
      file.endpoint ??
      'http://localhost:4400'
    ).replace(/\/$/, '');
    const project =
      o.project ?? process.env.LANTHRA_PROJECT ?? file.project ?? packageName() ?? 'varsayilan';
    const service = o.service ?? process.env.LANTHRA_SERVICE ?? `${project}-node`;
    const env =
      process.env.LANTHRA_ENV ?? (process.env.NODE_ENV === 'production' ? 'canli' : 'yerel');
    const key = o.key ?? process.env.LANTHRA_KEY;
    const share = rate(o.sampleRate ?? process.env.LANTHRA_SAMPLE_RATE);
    // The deployed commit as the host reports it (Railway, Dokploy), unless set explicitly.
    const release =
      o.release ??
      process.env.LANTHRA_RELEASE ??
      process.env.RAILWAY_GIT_COMMIT_SHA ??
      process.env.DOKPLOY_COMMIT_HASH;

    sdk = new NodeSDK({
      resource: resourceFromAttributes({
        'service.name': service,
        'lanthra.project': project,
        'lanthra.env': env,
        'lanthra.stack': 'node',
        'lanthra.pkg.version': PKG_VERSION,
        ...(share < 1 ? { 'lanthra.sample_rate': String(share) } : {}),
        ...(release ? { 'lanthra.release': release } : {}),
        ...gitInfo(),
      }),
      traceExporter: new OTLPTraceExporter({
        url: `${endpoint}/v1/traces`,
        headers: key ? { 'x-lanthra-key': key } : {},
      }),
      sampler: new ParentBasedSampler({
        root: share < 1 ? new TraceIdRatioBasedSampler(share) : new AlwaysOnSampler(),
      }),
      instrumentations: [
        new HttpInstrumentation({
          // Lanthra's own exporter calls must not be traced (they would loop).
          ignoreOutgoingRequestHook: (req) => String(req.path ?? '').startsWith('/v1/traces'),
        }),
        new ExpressInstrumentation(),
        new PgInstrumentation({ enhancedDatabaseReporting: false }),
        new UndiciInstrumentation(),
      ],
    });
    sdk.start();

    // Errors nothing caught: record them before the process dies (docs/07 §2). The monitor also
    // sees unhandled rejections; an 'unhandledRejection' listener would stop Node from crashing.
    process.on('uncaughtExceptionMonitor', (err) => recordError(err));
    const flush = () => {
      const limit = new Promise((done) => setTimeout(done, 2000).unref());
      return Promise.race([sdk?.shutdown(), limit]).catch(() => {});
    };
    // A SIGTERM listener turns off Node's default exit, so an app without its own handler is
    // ended again after the flush; an app with one decides itself.
    process.once('SIGTERM', () => {
      const alone = process.listenerCount('SIGTERM') === 0;
      void flush().then(() => {
        if (alone) process.kill(process.pid, 'SIGTERM');
      });
    });
    process.once('beforeExit', () => void flush());
  } catch {
    // Tracing must never stop the app from starting.
  }
}

/** Records an error on the active span (or a short span of its own). */
export function recordError(err: unknown): void {
  try {
    const e = err instanceof Error ? err : new Error(String(err));
    let span: Span | undefined = trace.getActiveSpan();
    const own = !span;
    if (!span) span = trace.getTracer(TRACER).startSpan('uncaught error');
    span.recordException(e);
    span.setStatus({ code: SpanStatusCode.ERROR, message: e.message });
    if (own) span.end();
  } catch {
    /* never throw from error reporting */
  }
}

/**
 * Express error middleware: records the error on the request's span, then passes it on so the
 * app's own error handling still runs. Add it after your routes: `app.use(lanthraErrorHandler())`.
 */
export function lanthraErrorHandler() {
  return (err: unknown, _req: unknown, _res: unknown, next: (e?: unknown) => void) => {
    recordError(err);
    next(err);
  };
}
