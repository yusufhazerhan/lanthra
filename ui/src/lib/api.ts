// Lanthra API client. The UI is served by the same server, so paths are same-origin.

export type Step = {
  seq: number;
  key: string;
  kind: string; // ekran, istek, veri, dis, is, servis
  parent: number;
  service: string;
  technical: string;
  repeat: number;
  duration_us: number;
  error: boolean;
  http_status?: number;
};

export type Name = { tr: string; en: string };

export type Flow = {
  flow_id: string;
  name: string;
  trigger_kind: string;
  screen?: string;
  action_label?: string;
  first_seen: string;
  last_seen: string;
  runs_24h: number;
  errors_24h: number;
  last_outcome: string;
  last_duration_us: number;
  state: string;
  steps: Step[];
  plain_name?: Name;
  estimated?: boolean;
  p50_us: number;
  p75_us: number;
  p95_us: number;
  speed: 'hizli' | 'kabul' | 'yavas' | 'az_ornek';
};

export type FlowDetail = Flow & {
  shapes: {
    shape_id: string;
    runs: number;
    errors: number;
    primary: boolean;
    ends_in_error: boolean;
    steps: Step[];
  }[];
  runs: {
    trace_id: string;
    shape_id: string;
    ts: string;
    duration_us: number;
    outcome: string;
    failed_seq: number;
    sampled_out?: boolean;
  }[];
};

export type PlainText = { title: string; what: string; cause: string; hint?: string };
export type Plain = {
  catalog_id?: string;
  confidence: string;
  tr: PlainText;
  en: PlainText;
  known: boolean;
};

export type Frame = {
  function?: string;
  file: string;
  line?: number;
  column?: number;
  in_app: boolean;
  resolved: boolean;
  raw?: string;
};

export type Issue = {
  numara: number;
  issue_id: string;
  kind: string;
  error_type: string;
  title: string;
  message?: string;
  state: string;
  state_changed: string;
  step_kind?: string;
  step?: string;
  screen?: string;
  top_frame?: Frame;
  symbolication: string;
  first_seen: string;
  last_seen: string;
  count: number;
  count_24h: number;
  sessions_24h: number;
  flows: string[];
  regressed_count: number;
  first_release?: string;
  http_status?: number;
  plain?: Plain;
};

export type IssueDetail = Issue & {
  frames: Frame[];
  occurrences: {
    trace_id: string;
    ts: string;
    flow_id: string;
    failed_seq: number;
    request?: Record<string, unknown>;
  }[];
  history: { ts: string; from: string; to: string; reason?: string }[];
  dispatches: { ts: string; via: string; note?: string; summary?: string; files?: string[] }[];
};

export type PromptResult = {
  numara: number;
  long: string;
  short: string;
  claude_link?: string;
  vscode_link?: string;
  link_error?: string;
  cwd?: string;
};

export type Ready = {
  durum: string;
  kuyruk_doluluk: number;
  depolama: { spans: number; exceptions: number; last_write: string; size_bytes: number };
  alim: Record<string, number>;
};

export type SetupCheck = {
  id: string;
  status: 'ok' | 'warn' | 'wait' | 'na';
  at?: string;
  n?: number;
  of?: number;
  detail?: string;
};

export type Setup = {
  project: string;
  env: string;
  checks: SetupCheck[];
  services: { service: string; stack: string; last_seen: string }[];
};

export type User = {
  id: number;
  email: string;
  name: string;
  role: string;
  created_at: string;
  last_login?: string;
  disabled?: boolean;
};
/** An extra page the server adds to the navigation (e.g. a hosted service's own settings). */
export type NavLink = { href: string; label: string; label_tr: string };
export type AuthState = {
  mode: 'local' | 'server';
  needs_setup?: boolean;
  user?: User;
  links?: NavLink[];
};
export type Token = {
  id: number;
  prefix: string;
  name: string;
  scope: string;
  created_at: string;
  expires_at?: string;
  last_used?: string;
  revoked_at?: string;
};
export type IngestKey = {
  id: number;
  prefix: string;
  kind: 'public' | 'secret';
  project: string;
  env: string;
  name: string;
  created_at: string;
  ends_at?: string;
  last_used?: string;
};
export type AuditEntry = {
  ts: string;
  actor: string;
  action: string;
  target?: string;
  detail?: string;
  ip?: string;
};

export type WorkspaceMember = { email: string; role: string };
export type Workspace = {
  id: number;
  name: string;
  projects: string[];
  members: WorkspaceMember[]; // only its admins and server admins see them
  role: string; // the signed-in person's role there, '' when not a member
};
export type AlertSettings = {
  repeat_minutes: number;
  quiet_start: number; // minutes after midnight, -1: no quiet hours
  quiet_end: number;
  tz: string;
  lang: string;
};
export type AlertChannel = { id: number; kind: string; url: string; kinds: string[] };
export type AlertLogEntry = {
  project: string;
  env: string;
  issue: number;
  kind: string;
  target: string;
  outcome: string;
  detail?: string;
  at: string;
};
export type Alerts = {
  settings: AlertSettings;
  mine: string[];
  kinds: string[];
  member: boolean;
  admin: boolean;
  email_enabled: boolean;
  links_enabled: boolean;
  channels?: AlertChannel[];
  recent?: AlertLogEntry[];
};

/**
 * The project and environment the panel shows; empty = the server's default. Remembered per
 * browser and added to every API call.
 */
export const scope = { env: read('lanthra.env'), project: read('lanthra.project') };

// A link from outside (an alert) names its project and environment: ?project=…&env=….
if (typeof location !== 'undefined') {
  const q = new URLSearchParams(location.search);
  const p = q.get('project');
  if (p && /^[a-z0-9][a-z0-9._-]{0,63}$/.test(p)) {
    remember('lanthra.project', p);
    scope.project = p;
    const e = q.get('env') ?? '';
    const env = /^[a-z0-9][a-z0-9._-]{0,63}$/.test(e) ? e : '';
    remember('lanthra.env', env);
    scope.env = env;
  }
}

/** The project's folder on this computer, for "send to agent" from a live server (docs/12 §13.2). */
export function localFolder(project: string): string {
  return read(`lanthra.cwd.${project}`);
}
export function setLocalFolder(project: string, path: string) {
  remember(`lanthra.cwd.${project}`, path.trim());
}

function read(key: string): string {
  try {
    return localStorage.getItem(key) ?? '';
  } catch {
    return '';
  }
}

function remember(key: string, v: string) {
  try {
    if (v) localStorage.setItem(key, v);
    else localStorage.removeItem(key);
  } catch {
    /* storage unavailable: the choice lasts until reload */
  }
}

export function setEnv(env: string) {
  remember('lanthra.env', env);
  scope.env = env;
}

export function setProject(project: string) {
  remember('lanthra.project', project);
  // A project's environments differ; start from the server's default one.
  setEnv('');
  scope.project = project;
}

function scoped(path: string): string {
  if (!path.startsWith('/api/')) return path;
  const q = new URLSearchParams();
  if (scope.project) q.set('project', scope.project);
  if (scope.env) q.set('env', scope.env);
  const s = q.toString();
  return s ? `${path}${path.includes('?') ? '&' : '?'}${s}` : path;
}

/** A 401 from a guarded endpoint: the session ended; go to the login page. */
function toLogin(body: { code?: string }) {
  if (body.code !== 'login_required' || typeof location === 'undefined') return;
  if (location.pathname === '/login' || location.pathname === '/welcome') return;
  location.assign(`/login?next=${encodeURIComponent(location.pathname + location.search)}`);
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(scoped(path), { headers: { accept: 'application/json' } });
  const body = await r.json().catch(() => ({}));
  if (r.status === 401) toLogin(body);
  if (!r.ok) throw new Error(body.hata ?? `${r.status}`);
  return body as T;
}

async function send<T>(method: string, path: string, data: unknown): Promise<T> {
  const r = await fetch(scoped(path), {
    method,
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(data),
  });
  const body = await r.json().catch(() => ({}));
  if (r.status === 401) toLogin(body);
  if (!r.ok) throw new Error(body.hata ?? `${r.status}`);
  return body as T;
}

async function del<T>(path: string): Promise<T> {
  const r = await fetch(scoped(path), { method: 'DELETE' });
  const body = await r.json().catch(() => ({}));
  if (r.status === 401) toLogin(body);
  if (!r.ok) throw new Error(body.hata ?? `${r.status}`);
  return body as T;
}

async function post<T>(path: string, data: unknown): Promise<T> {
  const r = await fetch(scoped(path), {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(data),
  });
  const body = await r.json().catch(() => ({}));
  if (r.status === 401) toLogin(body);
  if (!r.ok) throw new Error(body.hata ?? `${r.status}`);
  return body as T;
}

export const api = {
  flows: () => get<{ akislar: Flow[] }>('/api/flows').then((r) => r.akislar),
  flow: (id: string) => get<FlowDetail>(`/api/flows/${id}`),
  issues: () => get<{ sorunlar: Issue[] }>('/api/issues').then((r) => r.sorunlar),
  issue: (n: number) => get<IssueDetail>(`/api/issues/${n}`),
  prompt: (n: number, lang: string, note: string, cwd = '') =>
    get<PromptResult>(
      `/api/issues/${n}/prompt?lang=${lang}&note=${encodeURIComponent(note)}&cwd=${encodeURIComponent(cwd)}`,
    ),
  dispatch: (n: number, via: string, note: string, lang: string, cwd = '') =>
    post<PromptResult>(`/api/issues/${n}/dispatch`, { via, note, lang, cwd }),
  setState: (n: number, state: string, reason = '') =>
    post(`/api/issues/${n}/state`, { state, reason }),
  ready: () => get<Ready>('/readyz'),
  setup: () => get<Setup>('/api/setup'),
  authState: () => get<AuthState>('/api/auth/state'),
  projects: () =>
    get<{
      default: string;
      projects: { project: string; last_seen?: string; role?: string; sampling?: boolean }[];
    }>('/api/projects'),
  envs: () =>
    get<{ project: string; default: string; envs: { env: string; last_seen: string }[] }>(
      '/api/envs',
    ),
  login: (email: string, password: string) =>
    post<{ user: User }>('/api/auth/login', { email, password }),
  logout: () => post('/api/auth/logout', {}),
  createFirstAdmin: (code: string, email: string, name: string, password: string) =>
    post<{ user: User }>('/api/auth/setup', { code, email, name, password }),
  changePassword: (current: string, next: string) =>
    post('/api/auth/password', { current, new: next }),
  tokens: () => get<{ tokens: Token[] }>('/api/tokens').then((r) => r.tokens),
  createToken: (name: string, scope: string, days: number) =>
    post<{ token: Token; secret: string }>('/api/tokens', { name, scope, days }),
  revokeToken: (id: number) => del(`/api/tokens/${id}`),
  keys: () => get<{ keys: IngestKey[] }>('/api/keys').then((r) => r.keys),
  createKey: (kind: string, project: string, env: string, name: string) =>
    post<{ key: IngestKey; secret: string }>('/api/keys', { kind, project, env, name }),
  revokeKey: (id: number, graceHours: number) =>
    post(`/api/keys/${id}/revoke`, { grace_hours: graceHours }),
  users: () => get<{ users: User[] }>('/api/users').then((r) => r.users),
  createUser: (email: string, name: string, role: string, password: string) =>
    post<{ user: User }>('/api/users', { email, name, role, password }),
  updateUser: (id: number, change: { role?: string; disabled?: boolean }) =>
    send('PATCH', `/api/users/${id}`, change),
  sourcemaps: () =>
    get<{ releases: { release: string; maps: number; uploaded: string }[] }>(
      '/api/sourcemaps',
    ).then((r) => r.releases),
  erase: (by: 'session' | 'user', value: string) =>
    post<{ traces: number; spans: number; exceptions: number }>('/api/data/erase', { [by]: value }),
  workspaces: () => get<{ workspaces: Workspace[] }>('/api/workspaces').then((r) => r.workspaces),
  createWorkspace: (name: string) => post('/api/workspaces', { name }),
  deleteWorkspace: (id: number) => del(`/api/workspaces/${id}`),
  addWorkspaceProject: (id: number, project: string) =>
    post(`/api/workspaces/${id}/projects`, { project }),
  removeWorkspaceProject: (id: number, project: string) =>
    del(`/api/workspaces/${id}/projects/${encodeURIComponent(project)}`),
  setWorkspaceMember: (id: number, email: string, role: string) =>
    post(`/api/workspaces/${id}/members`, { email, role }),
  removeWorkspaceMember: (id: number, email: string) =>
    del(`/api/workspaces/${id}/members/${encodeURIComponent(email)}`),
  // Alert settings belong to a workspace; 0 is the projects that are in none.
  alerts: (ws: number) => get<Alerts>(`/api/alerts/${ws}`),
  setMyAlerts: (ws: number, kinds: string[]) => send('PUT', `/api/alerts/${ws}/me`, { kinds }),
  setAlertSettings: (ws: number, s: AlertSettings) => send('PUT', `/api/alerts/${ws}/settings`, s),
  addAlertChannel: (ws: number, kind: string, url: string, kinds: string[]) =>
    post<{ channel: AlertChannel; secret?: string }>(`/api/alerts/${ws}/channels`, {
      kind,
      url,
      kinds,
    }),
  deleteAlertChannel: (ws: number, id: number) => del(`/api/alerts/${ws}/channels/${id}`),
  testAlertChannel: (ws: number, id: number) => post(`/api/alerts/${ws}/channels/${id}/test`, {}),
  audit: () => get<{ entries: AuditEntry[] }>('/api/audit?limit=100').then((r) => r.entries),
};

export function ms(us: number): string {
  if (us >= 1_000_000) return `${(us / 1_000_000).toFixed(1)} s`;
  return `${Math.round(us / 1000)} ms`;
}

export function ago(iso: string, lang: string): string {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  const rtf = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
  if (s < 60) return rtf.format(-Math.round(s), 'second');
  if (s < 3600) return rtf.format(-Math.round(s / 60), 'minute');
  if (s < 86400) return rtf.format(-Math.round(s / 3600), 'hour');
  return rtf.format(-Math.round(s / 86400), 'day');
}
