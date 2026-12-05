import { LanthraBrowser } from '@lanthra/next/client';
import type { Metadata } from 'next';
import Link from 'next/link';
import type { ReactNode } from 'react';
import './globals.css';

export const metadata: Metadata = {
  title: 'Küçük Dükkân',
  description: 'Lanthra örnek uygulaması (Next.js + Supabase)',
};

export default function Duzen({ children }: { children: ReactNode }) {
  return (
    <html lang="tr">
      <body>
        <header className="ust">
          <Link href="/" className="logo">
            Küçük Dükkân
          </Link>
          <nav>
            <Link href="/">Ürünler</Link>
            <Link href="/sepet">Sepet</Link>
            <Link href="/siparisler">Siparişlerim</Link>
            <Link href="/giris">Giriş</Link>
          </nav>
        </header>
        <main>{children}</main>
        <LanthraBrowser project="kucuk-dukkan" />
      </body>
    </html>
  );
}
