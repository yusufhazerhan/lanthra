// Hata ve yavaşlık anahtarları (docs/16-test-stratejisi.md). Testler bunları
// /api/anahtarlar ucundan açıp kapatır; açılış değerleri KD_ANAHTARLAR ortam değişkeninden gelir.

export const HATA_ANAHTARLARI = [
  'H1',
  'H2',
  'H3',
  'H4',
  'H5',
  'H6',
  'H7',
  'H8',
  'H9',
  'H10',
  'H11',
  'H12',
] as const;
export const YAVASLIK_ANAHTARLARI = ['Y1', 'Y2', 'Y3', 'Y4', 'Y5', 'Y6', 'Y7', 'Y8'] as const;
export type Anahtar = (typeof HATA_ANAHTARLARI)[number] | (typeof YAVASLIK_ANAHTARLARI)[number];

const GECERLI = new Set<string>([...HATA_ANAHTARLARI, ...YAVASLIK_ANAHTARLARI]);

// Geliştirme sunucusunda modül yeniden yüklense de durum korunsun diye globalde tutulur.
const g = globalThis as unknown as { __kdAnahtarlar?: Set<Anahtar> };

function durum(): Set<Anahtar> {
  if (!g.__kdAnahtarlar) {
    g.__kdAnahtarlar = new Set(
      (process.env.KD_ANAHTARLAR ?? '')
        .split(',')
        .map((s) => s.trim().toUpperCase())
        .filter((s): s is Anahtar => GECERLI.has(s)),
    );
  }
  return g.__kdAnahtarlar;
}

export function acikMi(a: Anahtar): boolean {
  return durum().has(a);
}

export function acikAnahtarlar(): Anahtar[] {
  return [...durum()].sort();
}

export function ayarla(degisiklikler: Record<string, boolean>): Anahtar[] {
  const d = durum();
  for (const [k, v] of Object.entries(degisiklikler)) {
    const a = k.toUpperCase();
    if (!GECERLI.has(a)) throw new Error(`Bilinmeyen anahtar: ${k}`);
    if (v) d.add(a as Anahtar);
    else d.delete(a as Anahtar);
  }
  return acikAnahtarlar();
}

export function bekle(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms));
}
