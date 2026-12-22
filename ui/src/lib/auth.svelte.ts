// Who is signed in, and whether the server needs accounts at all (local mode does not).
import { type AuthState, api } from './api';

export const auth = $state<
  AuthState & { loaded: boolean; perProject: boolean; projectRole: string }
>({
  mode: 'local',
  loaded: false,
  perProject: false, // roles come per project (set by a program that embeds the server), not server-wide
  projectRole: '', // the signed-in person's role in the project on screen, when perProject
});

export async function loadAuth(): Promise<void> {
  try {
    const s = await api.authState();
    auth.mode = s.mode;
    auth.needs_setup = s.needs_setup;
    auth.user = s.user;
    auth.links = s.links;
  } catch {
    /* server restarting: keep what we had */
  }
  auth.loaded = true;
}

/** The role that decides what the person may do in the project on screen. */
function role(): string | undefined {
  return auth.perProject ? auth.projectRole : auth.user?.role;
}

export function canWrite(): boolean {
  return auth.mode === 'local' || role() === 'admin' || role() === 'developer';
}

/** Project admin: ingest keys, source maps, erasing data. */
export function isAdmin(): boolean {
  return auth.mode === 'local' || role() === 'admin';
}

/** Server admin: people and the audit log, which span every project. */
export function isServerAdmin(): boolean {
  return auth.mode === 'local' || auth.user?.role === 'admin';
}
