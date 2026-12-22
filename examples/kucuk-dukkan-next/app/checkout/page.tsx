'use client';

import Link from 'next/link';
import { useState } from 'react';
import { api } from '@/lib/client';

// Screen: Checkout (/checkout). S5.
export default function Checkout() {
  const [status, setStatus] = useState<'ready' | 'sending' | 'done'>('ready');
  const [message, setMessage] = useState<string | null>(null);

  async function placeOrder() {
    setStatus('sending');
    setMessage(null);
    try {
      const result = await api<{ order: number }>('/api/order', {
        method: 'POST',
        body: JSON.stringify({ unique_key: crypto.randomUUID() }),
      });
      setStatus('done');
      setMessage(`Your order was placed (#${result.order}).`);
    } catch (e) {
      setStatus('ready');
      setMessage((e as Error).message);
    }
  }

  return (
    <>
      <h1>Checkout</h1>
      {status === 'done' ? (
        <p>
          {message} <Link href="/orders">My orders</Link>
        </p>
      ) : (
        <>
          <p className="message">No card details needed; a fake service takes the payment.</p>
          <button type="button" onClick={placeOrder} disabled={status === 'sending'}>
            Place order
          </button>
          {message && <p className="error">{message}</p>}
        </>
      )}
    </>
  );
}
