'use client';

import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { api, money, useSwitches } from '@/lib/client';

type Item = { id: number; quantity: number; product: { id: number; name: string; price: number } };

// Screen: Cart (/cart). S7.
export default function Cart() {
  const switches = useSwitches();
  const [items, setItems] = useState<Item[] | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const load = useCallback(() => {
    api<Item[]>('/api/cart')
      .then(setItems)
      .catch((e: Error) => setMessage(e.message));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  async function remove(itemId: number) {
    // H9: the page calls an address that does not exist (404).
    const path = switches.has('H9') ? `/api/cart-item/${itemId}` : `/api/cart/${itemId}`;
    try {
      await api(path, { method: 'DELETE' });
      load();
    } catch (e) {
      setMessage((e as Error).message);
    }
  }

  const total = items?.reduce((t, k) => t + Number(k.product.price) * k.quantity, 0) ?? 0;

  return (
    <>
      <h1>Cart</h1>
      {message && <p className="error">{message}</p>}
      {items?.length === 0 && <p className="message">Your cart is empty.</p>}
      {items?.map((k) => (
        <div className="row" key={k.id}>
          <span>
            {k.product.name} × {k.quantity}
          </span>
          <span>{money(Number(k.product.price) * k.quantity)}</span>
          <button type="button" className="secondary" onClick={() => remove(k.id)}>
            Remove
          </button>
        </div>
      ))}
      {items && items.length > 0 && (
        <p>
          Total: <strong>{money(total)}</strong> · <Link href="/checkout">Go to checkout</Link>
        </p>
      )}
    </>
  );
}
