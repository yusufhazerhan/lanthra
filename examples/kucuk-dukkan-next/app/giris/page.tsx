'use client';

import { useRouter } from 'next/navigation';
import { type FormEvent, useState } from 'react';
import { api } from '@/lib/istemci';

// Ekran: Giriş (/giris). S4. Test kullanıcıları: supabase/seed.sql
export default function Giris() {
  const yonlendir = useRouter();
  const [hata, setHata] = useState<string | null>(null);

  async function gonder(olay: FormEvent<HTMLFormElement>) {
    olay.preventDefault();
    const veri = new FormData(olay.currentTarget);
    try {
      await api('/api/giris', {
        method: 'POST',
        body: JSON.stringify({ eposta: veri.get('eposta'), parola: veri.get('parola') }),
      });
      yonlendir.push('/');
    } catch (e) {
      setHata((e as Error).message);
    }
  }

  return (
    <>
      <h1>Giriş</h1>
      <form onSubmit={gonder}>
        <label>
          E-posta
          <input name="eposta" type="email" autoComplete="username" required />
        </label>
        <label>
          Parola
          <input name="parola" type="password" autoComplete="current-password" required />
        </label>
        <button type="submit">Giriş yap</button>
        {hata && <p className="hata">{hata}</p>}
      </form>
    </>
  );
}
