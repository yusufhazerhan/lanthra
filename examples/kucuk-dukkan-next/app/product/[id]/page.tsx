'use client';

import { useParams, useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { api, money, RequestError, useSwitches } from '@/lib/client';

type Product = { id: number; name: string; price: number; image: string | null; summary: string };

// Screen: Product details (/product/[id]). S2, S3.
export default function ProductDetails() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const switches = useSwitches();
  const [product, setProduct] = useState<Product | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    api<Product>(`/api/products/${id}`)
      .then(setProduct)
      .catch((e: Error) => setMessage(e.message));
  }, [id]);

  async function addToCart() {
    // Y6: long browser work on a click (poor INP).
    if (switches.has('Y6')) {
      const end = performance.now() + 400;
      while (performance.now() < end) {
        /* keep the main thread busy */
      }
    }
    // H5: an undefined value behind the "Add to cart" button. The body is built outside the try, so
    // the error is not caught and reaches the browser as an unhandled one (as in real apps).
    const choice = switches.has('H5')
      ? (undefined as unknown as { quantity: number })
      : { quantity: 1 };
    const body = JSON.stringify({ product: product?.id, quantity: choice.quantity });
    try {
      await api('/api/cart', { method: 'POST', body });
      setMessage('Added to the cart.');
    } catch (e) {
      if (e instanceof RequestError && e.status === 401) router.push('/login');
      else setMessage((e as Error).message);
    }
  }

  if (!product) return <p className={message ? 'error' : 'message'}>{message ?? 'Loading…'}</p>;
  return (
    <>
      <h1>{product.name}</h1>
      {product.image ? <img src={product.image} alt="" width={320} height={240} /> : null}
      <p>{product.summary || 'No description.'}</p>
      <p>
        <strong>{money(product.price)}</strong>
      </p>
      <button type="button" onClick={addToCart}>
        Add to cart
      </button>
      {message && <p className="message">{message}</p>}
    </>
  );
}
