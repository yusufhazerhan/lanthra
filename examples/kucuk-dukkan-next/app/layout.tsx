import { LanthraBrowser } from '@lanthra/next/client';
import type { Metadata } from 'next';
import Link from 'next/link';
import type { ReactNode } from 'react';
import './globals.css';

export const metadata: Metadata = {
  title: 'Küçük Dükkân',
  description: 'Lanthra example app (Next.js + Supabase)',
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <header className="top">
          <Link href="/" className="logo">
            Küçük Dükkân
          </Link>
          <nav>
            <Link href="/">Products</Link>
            <Link href="/cart">Cart</Link>
            <Link href="/orders">My orders</Link>
            <Link href="/login">Sign in</Link>
          </nav>
        </header>
        <main>{children}</main>
        <LanthraBrowser project="kucuk-dukkan" />
      </body>
    </html>
  );
}
