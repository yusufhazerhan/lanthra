import { LanthraProvider } from '@lanthra/react-native';
import { LanthraExpoRouter } from '@lanthra/react-native/expo-router';
import { Stack } from 'expo-router';

export default function RootLayout() {
  return (
    <LanthraProvider
      project="kucuk-dukkan"
      endpoint={process.env.EXPO_PUBLIC_LANTHRA_ENDPOINT}
      ingestKey={process.env.EXPO_PUBLIC_LANTHRA_KEY}
    >
      <LanthraExpoRouter />
      <Stack screenOptions={{ headerTitle: 'Küçük Dükkân' }} />
    </LanthraProvider>
  );
}
