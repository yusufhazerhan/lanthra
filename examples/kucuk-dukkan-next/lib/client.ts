'use client';

import { useEffect, useState } from 'react';

// Browser-side helpers. Every request goes to /api/... on the same origin.

export class RequestError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

// Linking traces (traceparent) is @lanthra/browser's job; this is plain fetch.
export async function api<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...options,
    headers: { 'content-type': 'application/json', ...(options?.headers ?? {}) },
  });
  if (response.status === 204) return undefined as T;
  const body = await response.json().catch(() => ({}));
  if (!response.ok)
    throw new RequestError(response.status, body.error ?? `Request failed (${response.status})`);
  return body as T;
}

// Switches that are on; needed for the problems that happen in the browser (H5, H8, H9, Y6, Y7).
export function useSwitches(): Set<string> {
  const [on, setOn] = useState<Set<string>>(new Set());
  useEffect(() => {
    api<{ on: string[] }>('/api/switches')
      .then((d) => setOn(new Set(d.on)))
      .catch(() => {});
  }, []);
  return on;
}

export function money(amount: number | string): string {
  return `$${Number(amount).toFixed(2)}`;
}
