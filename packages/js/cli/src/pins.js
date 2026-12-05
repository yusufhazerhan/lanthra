// Package versions `lanthra init` installs. @vercel/otel 2.3.0 declares peer ranges that the newest
// OpenTelemetry releases do not satisfy (F2), so the whole set is pinned
// and moves together. `lanthra doctor` compares installed versions against this table.

export const LANTHRA_VERSION = '0.1.0';

/** Runtime dependencies for a Next.js app. Exact versions; order is install order. */
export const NEXT_DEPS = {
  '@lanthra/next': LANTHRA_VERSION,
  '@vercel/otel': '2.3.0',
  '@opentelemetry/api': '1.9.1',
  '@opentelemetry/api-logs': '0.223.2',
  '@opentelemetry/instrumentation': '0.223.2',
  '@opentelemetry/resources': '2.12.1',
  '@opentelemetry/sdk-logs': '0.223.2',
  '@opentelemetry/sdk-metrics': '2.12.1',
  '@opentelemetry/sdk-trace-base': '2.12.1',
};

/** Runtime dependency for plain Node.js servers; it brings its own OpenTelemetry set. */
export const NODE_DEPS = {
  '@lanthra/node': LANTHRA_VERSION,
};

/** Runtime dependency for React Native and Expo apps (docs/06). */
export const MOBILE_DEPS = {
  '@lanthra/react-native': LANTHRA_VERSION,
};

/** Development dependencies: the CLI itself, so `npx lanthra` resolves to the pinned copy. */
export const DEV_DEPS = {
  lanthra: LANTHRA_VERSION,
};

/** @lanthra/next depends on @lanthra/browser; a local install must bring both tarballs. */
export const LOCAL_EXTRAS = { '@lanthra/next': ['@lanthra/browser'] };

/** Workspace folders (under LANTHRA_PACKAGES_DIR) when testing packages from a checkout. */
export const LOCAL_PACKAGE_DIRS = {
  '@lanthra/browser': 'browser',
  '@lanthra/next': 'next',
  '@lanthra/node': 'node',
  '@lanthra/react-native': 'react-native',
  lanthra: 'cli',
};
