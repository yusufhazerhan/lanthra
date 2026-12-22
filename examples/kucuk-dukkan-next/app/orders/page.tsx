'use client';

import { useEffect, useState } from 'react';
import { api, money, useSwitches } from '@/lib/client';

type Order = {
  id: number;
  total: number;
  status: string;
  created_at: string;
  order_items: { product_id: number; quantity: number; price: number }[];
};

// Screen: My orders (/orders). S6.
export default function Orders() {
  const switches = useSwitches();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const request = api<Order[]>('/api/orders');
    // H8: an unhandled promise rejection in the browser, on every load while the switch is on.
    if (switches.has('H8')) {
      request.then((s) => {
        setOrders(s);
        throw new Error('Could not work out the order summary');
      });
      return;
    }
    request.then(setOrders).catch((e: Error) => setError(e.message));
  }, [switches]);

  return (
    <>
      <h1>My orders</h1>
      {error && <p className="error">{error}</p>}
      {orders?.length === 0 && <p className="message">You have no orders yet.</p>}
      {orders?.map((s) => (
        <div className="row" key={s.id}>
          <span>#{s.id}</span>
          <span>{new Date(s.created_at).toLocaleString('en-US')}</span>
          <span>{s.order_items.length} item(s)</span>
          <span>{money(s.total)}</span>
          <span>{s.status}</span>
        </div>
      ))}
    </>
  );
}
