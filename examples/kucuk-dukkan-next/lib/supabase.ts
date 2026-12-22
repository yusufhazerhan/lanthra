import { createClient, type SupabaseClient } from '@supabase/supabase-js';
import { isOn } from './switches';

// Server-side Supabase client (service role). Never sent to the browser.
let client: SupabaseClient | null = null;

export function db(): SupabaseClient {
  // H7: the database cannot be reached. Points at a closed port, which refuses the connection.
  if (isOn('H7')) {
    return createClient('http://127.0.0.1:1', serviceKey(), { auth: { persistSession: false } });
  }
  if (!client) {
    const url = process.env.SUPABASE_URL;
    if (!url) throw new Error('SUPABASE_URL is not set (see .env.example)');
    client = createClient(url, serviceKey(), { auth: { persistSession: false } });
  }
  return client;
}

function serviceKey(): string {
  const k = process.env.SUPABASE_SERVICE_ROLE_KEY;
  if (!k) throw new Error('SUPABASE_SERVICE_ROLE_KEY is not set (see .env.example)');
  return k;
}

// Turns a Supabase error into one that can be thrown; keeps the Postgres code (e.g. 23505).
export function dbError(e: { message: string; code?: string; details?: string | null }): Error {
  const h = new Error(`Database error${e.code ? ` (${e.code})` : ''}: ${e.message}`);
  (h as Error & { code?: string }).code = e.code;
  return h;
}
