# @lanthra/react-native

Lanthra for React Native and Expo apps. It records what happens on the phone (screens, touches,
requests and JavaScript errors) and links each request to your server's trace, so Lanthra can
show a broken flow from the tap to the database and hand the fix to your coding agent.

The easiest setup is to let your agent run `npx lanthra init` in the app folder. By hand:

```sh
npm install @lanthra/react-native
```

```tsx
// app/_layout.tsx (Expo Router)
import { Stack } from 'expo-router';
import { LanthraProvider } from '@lanthra/react-native';
import { LanthraExpoRouter } from '@lanthra/react-native/expo-router';

export default function RootLayout() {
  return (
    <LanthraProvider
      project="my-app"
      endpoint={process.env.EXPO_PUBLIC_LANTHRA_ENDPOINT}
      ingestKey={process.env.EXPO_PUBLIC_LANTHRA_KEY}
    >
      <LanthraExpoRouter />
      <Stack />
    </LanthraProvider>
  );
}
```

With React Navigation instead of Expo Router, call `lanthra.setScreen(routeName)` from the
container's `onStateChange`.

## Reaching Lanthra from a phone

Locally, Lanthra listens on your computer only (127.0.0.1), on purpose. Set
`EXPO_PUBLIC_LANTHRA_ENDPOINT` to the address that reaches it from where the app runs:

| App runs on | `EXPO_PUBLIC_LANTHRA_ENDPOINT` |
| --- | --- |
| Web, iOS Simulator | `http://localhost:4400` (the default) |
| Android Emulator | `http://10.0.2.2:4400` (the emulator's name for your computer) |
| Android phone on USB | `http://localhost:4400`, after `adb reverse tcp:4400 tcp:4400` |
| iPhone, or a phone on Wi-Fi | A Lanthra server in server mode, with a public ingest key |

`npx lanthra dev` prints the same table. Lanthra does not open itself to your network in local
mode, because anyone on the network could then send it data.

## What is recorded

| Recorded | Never recorded |
| --- | --- |
| Screen templates (`/product/[id]`, not the filled-in path) | Text field values and keystrokes |
| The name of what was tapped (its `lanthra` prop, accessibility label or visible text) | Screenshots or screen contents |
| Requests: method, URL path, status, timing | Request and response bodies |
| JavaScript errors and unhandled promise rejections, with stack | Anything from device storage |
| OS name and version, app version | Device ids, location, contacts |

Name a control yourself with the `lanthra` prop: `<Pressable lanthra="Checkout">`.

Events wait in a small queue while the phone is offline (newest 500 kept) and are sent when it
is back. The package never throws into your app.

## Options

| Option | Meaning |
| --- | --- |
| `project` | Project id on the Lanthra server |
| `endpoint` | Lanthra server address (default `http://localhost:4400`) |
| `ingestKey` | Public ingest key (`lth_pub_…`) for a server in server mode. Never a secret key (`key` when calling `lanthra.init` directly) |
| `env` | Environment name, the same as your server reports |
| `propagateTo` | Hosts that get a `traceparent` header (default: every http(s) request) |
| `release`, `appVersion` | Build and app version; `release` must match uploaded source maps |
| `sampleRate` | Share of traces to keep (0–1) |

Readable stack traces for release builds: React Native's release build writes the composed
Hermes map next to the bundle. Upload it with the same `release` the app sends, for example on
Android:

```sh
npx lanthra sourcemaps upload --build android/app/build/generated/sourcemaps/react/release --release <release>
```

Over-the-air updates (`expo-updates`) are not mapped yet.

Licence: Apache-2.0.
