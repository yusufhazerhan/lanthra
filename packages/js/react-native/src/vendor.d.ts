// The few React Native and Expo Router APIs this package uses, so it builds without installing
// either here. The app's own type definitions replace these when it compiles.

declare module 'react-native' {
  import type { ComponentType, ReactNode } from 'react';
  export const Platform: { OS: string; Version?: string | number };
  export const AppState: {
    addEventListener(type: 'change', listener: (state: string) => void): { remove(): void };
  };
  export const View: ComponentType<{
    style?: unknown;
    onTouchStart?: (e: unknown) => void;
    children?: ReactNode;
  }>;
}

declare module 'expo-router' {
  export function useSegments(): string[];
}
