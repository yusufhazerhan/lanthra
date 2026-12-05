-- Küçük Dükkân şeması (docs/16-test-stratejisi.md, "Veri").
-- Beş yığında aynı şema; tablo ve alan adları değiştirilmez.

create table public.urunler (
  kimlik bigint generated always as identity primary key,
  ad text not null,
  fiyat numeric(10, 2) not null check (fiyat >= 0),
  stok integer not null default 0,
  gorsel text,
  aciklama text -- H1 için bir üründe kasıtlı olarak boş
);

create table public.kullanicilar (
  kimlik bigint generated always as identity primary key,
  eposta text not null unique,
  parola_ozeti text not null
);

create table public.sepet_kalemleri (
  kimlik bigint generated always as identity primary key,
  kullanici bigint not null references public.kullanicilar (kimlik) on delete cascade,
  urun bigint not null references public.urunler (kimlik),
  adet integer not null check (adet > 0)
);

create table public.siparisler (
  kimlik bigint generated always as identity primary key,
  kullanici bigint not null references public.kullanicilar (kimlik),
  tutar numeric(10, 2) not null,
  durum text not null default 'bekliyor' check (durum in ('bekliyor', 'odendi', 'basarisiz')),
  tekil_anahtar text not null unique, -- H2: aynı anahtarla ikinci yazım benzersizlik ihlali verir
  olusturma timestamptz not null default now()
);

create table public.siparis_kalemleri (
  kimlik bigint generated always as identity primary key,
  siparis bigint not null references public.siparisler (kimlik) on delete cascade,
  urun bigint not null references public.urunler (kimlik),
  adet integer not null,
  fiyat numeric(10, 2) not null
);

-- Uygulama yalnız sunucu tarafından, service role ile erişir. RLS açık, politika yok:
-- tarayıcıdan anon anahtarla doğrudan erişim kapalıdır.
alter table public.urunler enable row level security;
alter table public.kullanicilar enable row level security;
alter table public.sepet_kalemleri enable row level security;
alter table public.siparisler enable row level security;
alter table public.siparis_kalemleri enable row level security;

-- Y2: ürün listesinde yapay olarak bekletilen sorgu.
create function public.yavas_urunler(bekleme_sn double precision default 1.5)
returns setof public.urunler
language sql
as $$
  select pg_sleep(bekleme_sn);
  select * from public.urunler order by kimlik;
$$;
