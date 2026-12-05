// Expo Router adapter: reports the current screen as a route template ("/urun/[id]"), never the
// filled-in path, so ids and other personal values stay out of screen names.

import { useSegments } from 'expo-router';
import { useEffect } from 'react';
import { lanthra } from './core.js';

/** routeOf turns Expo Router segments into a template; groups like "(tabs)" are not part of it. */
export function routeOf(segments: readonly string[]): string {
  const parts = segments.filter((s) => !(s.startsWith('(') && s.endsWith(')')));
  return `/${parts.join('/')}`;
}

/** Put once inside the root layout: <LanthraExpoRouter />. */
export function LanthraExpoRouter(): null {
  const segments = useSegments();
  const route = routeOf(segments);
  useEffect(() => {
    lanthra.setScreen(route);
  }, [route]);
  return null;
}
