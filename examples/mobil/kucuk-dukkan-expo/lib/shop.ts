// The Küçük Dükkân API (../../kucuk-dukkan-next) and the mobile bug switches (docs/16).
//
// M1: the product screen reads the price from the wrong field and crashes (TypeError).
// M2: "Add to cart" calls the wrong address; the request fails and the rejection is not caught.
// The server's switches (H1, Y2, …) are turned on in the Next.js example; this app only sees them.

export const API = (process.env.EXPO_PUBLIC_API ?? 'http://localhost:3000').replace(/\/$/, '');

const on = new Set(
  (process.env.EXPO_PUBLIC_KD_SWITCHES ?? '')
    .split(',')
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean),
);

export function isOn(name: 'M1' | 'M2'): boolean {
  return on.has(name);
}

export type Product = { id: number; name: string; price: number; description?: string | null };

export async function products(): Promise<Product[]> {
  const r = await fetch(`${API}/api/products`);
  if (!r.ok) throw new Error(`Could not load the products (${r.status})`);
  return r.json();
}

export async function product(id: string): Promise<Product> {
  const r = await fetch(`${API}/api/products/${encodeURIComponent(id)}`);
  if (!r.ok) throw new Error(`Could not load the product (${r.status})`);
  return r.json();
}

export async function addToCart(id: number): Promise<string> {
  // M2: the wrong port; the request never arrives.
  const address = isOn('M2') ? API.replace(/:\d+$/, ':3999') : API;
  const r = await fetch(`${address}/api/cart`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ product: id, quantity: 1 }),
  });
  if (r.status === 401) return 'Sign in on the website first to add to the cart.';
  if (!r.ok) return `Could not add it to the cart (${r.status}).`;
  return 'Added to the cart.';
}
