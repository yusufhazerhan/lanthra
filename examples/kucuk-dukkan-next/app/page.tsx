'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { api, money, useSwitches } from '@/lib/client';

type Product = { id: number; name: string; price: number; image: string | null };

// Screen: Products (/). S1.
export default function Products() {
  const switches = useSwitches();
  const [products, setProducts] = useState<Product[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState(false);

  useEffect(() => {
    api<Product[]>('/api/products')
      .then(setProducts)
      .catch((e: Error) => setError(e.message));
  }, []);

  // Y7: late content pushes the page down (poor CLS).
  useEffect(() => {
    if (!switches.has('Y7')) return;
    const t = setTimeout(() => setNotice(true), 1200);
    return () => clearTimeout(t);
  }, [switches]);

  return (
    <>
      {notice && <div className="notice">Free shipping this week!</div>}
      <h1>Products</h1>
      {error && <p className="error">{error}</p>}
      {!products && !error && <p className="message">Loading…</p>}
      <div className="grid">
        {products?.map((u, i) => (
          <Link key={`${u.id}-${i}`} href={`/product/${u.id}`} className="card">
            {u.image ? <img src={u.image} alt="" width={200} height={150} /> : null}
            <strong>{u.name}</strong>
            <div>{money(u.price)}</div>
          </Link>
        ))}
      </div>
    </>
  );
}
