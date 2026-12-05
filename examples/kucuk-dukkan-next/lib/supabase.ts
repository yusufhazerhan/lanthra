import { createClient, type SupabaseClient } from '@supabase/supabase-js';
import { acikMi } from './anahtarlar';

// Sunucu tarafı Supabase istemcisi (service role). Tarayıcıya hiçbir zaman gönderilmez.
let istemci: SupabaseClient | null = null;

export function db(): SupabaseClient {
  // H7: veritabanına bağlanılamıyor. Kapalı bir porta yönlendirilir; bağlantı reddedilir.
  if (acikMi('H7')) {
    return createClient('http://127.0.0.1:1', anahtar(), { auth: { persistSession: false } });
  }
  if (!istemci) {
    const url = process.env.SUPABASE_URL;
    if (!url) throw new Error('SUPABASE_URL tanımlı değil (.env.example dosyasına bak)');
    istemci = createClient(url, anahtar(), { auth: { persistSession: false } });
  }
  return istemci;
}

function anahtar(): string {
  const k = process.env.SUPABASE_SERVICE_ROLE_KEY;
  if (!k) throw new Error('SUPABASE_SERVICE_ROLE_KEY tanımlı değil (.env.example dosyasına bak)');
  return k;
}

// Supabase hatasını fırlatılabilir bir hataya çevirir; Postgres kodu (örn. 23505) korunur.
export function veriHatasi(e: { message: string; code?: string; details?: string | null }): Error {
  const h = new Error(`Veritabanı hatası${e.code ? ` (${e.code})` : ''}: ${e.message}`);
  (h as Error & { code?: string }).code = e.code;
  return h;
}
