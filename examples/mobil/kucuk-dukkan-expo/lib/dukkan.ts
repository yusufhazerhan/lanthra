// Küçük Dükkân API'si (../../kucuk-dukkan-next) ve mobil hata anahtarları (docs/16).
//
// M1: ürün detayında fiyat yanlış alandan okunur; ekran çöker (TypeError).
// M2: "Sepete ekle" yanlış adrese gider; istek ağ hatasıyla düşer, söz reddi yakalanmaz.
// Sunucudaki anahtarlar (H1, Y2, …) Next.js örneğinde açılır; bu uygulama onları yalnız görür.

export const API = (process.env.EXPO_PUBLIC_API ?? 'http://localhost:3000').replace(/\/$/, '');

const acik = new Set(
  (process.env.EXPO_PUBLIC_KD_ANAHTARLAR ?? '')
    .split(',')
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean),
);

export function acikMi(anahtar: 'M1' | 'M2'): boolean {
  return acik.has(anahtar);
}

export type Urun = { kimlik: number; ad: string; fiyat: number; aciklama?: string | null };

export async function urunler(): Promise<Urun[]> {
  const r = await fetch(`${API}/api/urunler`);
  if (!r.ok) throw new Error(`Ürünler alınamadı (${r.status})`);
  return r.json();
}

export async function urun(kimlik: string): Promise<Urun> {
  const r = await fetch(`${API}/api/urunler/${encodeURIComponent(kimlik)}`);
  if (!r.ok) throw new Error(`Ürün alınamadı (${r.status})`);
  return r.json();
}

export async function sepeteEkle(kimlik: number): Promise<string> {
  // M2: port yanlış; istek hiç ulaşmaz.
  const adres = acikMi('M2') ? API.replace(/:\d+$/, ':3999') : API;
  const r = await fetch(`${adres}/api/sepet`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ urun: kimlik, adet: 1 }),
  });
  if (r.status === 401) return 'Sepete eklemek için önce web sitesinden giriş yap.';
  if (!r.ok) return `Sepete eklenemedi (${r.status}).`;
  return 'Sepete eklendi.';
}
