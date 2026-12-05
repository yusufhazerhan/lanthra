// LanthraProvider wraps the app's root: it starts Lanthra once and notices touches without taking
// them (the handler only observes; the touched element still gets the press). On the web build a
// mouse sends clicks, not touches, and React Native Web does not pass click handlers through, so
// there it listens for clicks on the document and finds React's element from the DOM node.

import { createElement, type ReactNode, useEffect } from 'react';
import { Platform, View } from 'react-native';
import { type LanthraOptions, lanthra } from './core.js';
import { describeTouch } from './touch.js';

// React keeps a prop named "key" to itself, so the ingest key is "ingestKey" here.
export type LanthraProviderProps = Omit<LanthraOptions, 'key'> & {
  /** Public ingest key (lth_pub_…) for a server in server mode. Never a secret key. */
  ingestKey?: string;
  children?: ReactNode;
};

function onTouch(e: unknown) {
  const t = describeTouch(e);
  if (t) lanthra.touched(t.label, t.target);
}

// onClick (web): React DOM keeps the element's fiber on the node under a "__reactFiber$…" key.
function onClick(e: Event) {
  try {
    const node = e.target as Record<string, unknown> | null;
    const key = node && Object.keys(node).find((k) => k.startsWith('__reactFiber$'));
    if (key) onTouch({ _targetInst: node[key] });
  } catch {
    /* never throw into the app */
  }
}

export function LanthraProvider({ children, ingestKey, ...options }: LanthraProviderProps) {
  // init in render, not an effect: the first screen's requests start before effects run.
  lanthra.init({ ...options, key: ingestKey });
  useEffect(() => {
    const doc = (globalThis as { document?: Document }).document;
    if (Platform.OS === 'web' && doc) doc.addEventListener('click', onClick, true);
    return () => {
      doc?.removeEventListener('click', onClick, true);
      lanthra.flush();
    };
  }, []);
  const listen = Platform.OS === 'web' ? {} : { onTouchStart: onTouch };
  return createElement(View, { style: { flex: 1 }, ...listen }, children);
}
