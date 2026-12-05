'use client';

// @lanthra/next/client: put <LanthraBrowser /> inside <body> in app/layout.tsx.
// Reports the route template ("/urun/[id]") instead of the concrete path ("/urun/5").
import { type LanthraOptions, lanthra } from '@lanthra/browser';
import { useParams, usePathname } from 'next/navigation';
import { useEffect, useRef } from 'react';

// React keeps a prop named "key" to itself, so the ingest key is "ingestKey" here (as in
// @lanthra/react-native); NEXT_PUBLIC_LANTHRA_KEY is the usual way to set it.
type Props = Partial<Omit<LanthraOptions, 'route' | 'key'>> & { ingestKey?: string };

/** Turns "/urun/5" + {id: "5"} into "/urun/[id]". Catch-all params become "[...name]". */
export function routeTemplate(
  pathname: string,
  params: Record<string, string | string[] | undefined>,
): string {
  let out = pathname;
  for (const [name, value] of Object.entries(params)) {
    if (value === undefined) continue;
    if (Array.isArray(value)) {
      const joined = value.map(encodeURIComponent).join('/');
      if (joined) out = out.replace(`/${joined}`, `/[...${name}]`);
    } else {
      out = out.replace(
        new RegExp(`/${escapeRegExp(encodeURIComponent(value))}(?=/|$)`),
        `/[${name}]`,
      );
    }
  }
  return out;
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

export function LanthraBrowser(props: Props) {
  const pathname = usePathname();
  const params = useParams() ?? {};
  const template = useRef(pathname);
  template.current = routeTemplate(pathname, params as Record<string, string | string[]>);
  // Init during the first client render, not in an effect: every component's effects (where
  // pages start their data fetches) run after all renders, so fetch is already wrapped by
  // then. init is idempotent; later prop changes are ignored on purpose.
  if (typeof window !== 'undefined' && process.env.NEXT_PUBLIC_LANTHRA_DISABLED !== '1') {
    lanthra.init({
      project: props.project ?? process.env.NEXT_PUBLIC_LANTHRA_PROJECT ?? 'varsayilan',
      endpoint: props.endpoint ?? process.env.NEXT_PUBLIC_LANTHRA_ENDPOINT,
      propagateTo: props.propagateTo,
      service: props.service,
      key: props.ingestKey ?? process.env.NEXT_PUBLIC_LANTHRA_KEY,
      release:
        props.release ??
        process.env.NEXT_PUBLIC_LANTHRA_RELEASE ??
        process.env.NEXT_PUBLIC_VERCEL_GIT_COMMIT_SHA,
      sampleRate: props.sampleRate ?? Number(process.env.NEXT_PUBLIC_LANTHRA_SAMPLE_RATE || 1),
      // Same rule as registerLanthra on the server, so a click and its request share one environment.
      env:
        props.env ??
        process.env.NEXT_PUBLIC_LANTHRA_ENV ??
        (process.env.NODE_ENV === 'production' ? 'canli' : 'yerel'),
      route: () => template.current,
    });
  }

  // Tell the SDK about client-side navigations (it reads the template through `route`).
  useEffect(() => {
    if (pathname) lanthra.routeChanged();
  }, [pathname]);

  return null;
}
