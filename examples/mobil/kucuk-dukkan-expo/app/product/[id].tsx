// S2 and S3 (mobile): product details and adding to the cart.
import { useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { addToCart, isOn, type Product, product } from '../../lib/shop';

function priceText(u: Product): string {
  // M1: the price is read from a field that does not exist, and the screen crashes.
  if (isOn('M1')) {
    const wrong = u as unknown as { priceInfo: { amount: number } };
    return `$${wrong.priceInfo.amount.toFixed(2)}`;
  }
  return `$${u.price.toFixed(2)}`;
}

export default function Details() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const [u, setU] = useState<Product | null>(null);
  const [message, setMessage] = useState('');

  useEffect(() => {
    product(id)
      .then(setU)
      .catch((e: Error) => setMessage(e.message));
  }, [id]);

  if (!u) return <Text style={s.info}>{message || 'Loading…'}</Text>;
  return (
    <View style={s.box}>
      <Text style={s.name}>{u.name}</Text>
      <Text style={s.price}>{priceText(u)}</Text>
      <Pressable
        style={s.button}
        accessibilityRole="button"
        onPress={() => {
          // With M2 on this promise rejects and is not caught (on purpose).
          addToCart(u.id).then(setMessage);
        }}
      >
        <Text style={s.buttonText}>Add to cart</Text>
      </Pressable>
      {message ? <Text style={s.info}>{message}</Text> : null}
    </View>
  );
}

const s = StyleSheet.create({
  box: { padding: 16, gap: 12 },
  name: { fontSize: 20, color: '#1c1917' },
  price: { fontSize: 16, color: '#57534e' },
  button: { backgroundColor: '#c2410c', padding: 14, borderRadius: 8, minHeight: 44 },
  buttonText: { color: '#ffffff', fontSize: 16, textAlign: 'center' },
  info: { padding: 16, color: '#57534e' },
});
