// S1 (mobile): the product list. Tapping a product opens its details.
import { Link } from 'expo-router';
import { useEffect, useState } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { type Product, products } from '../lib/shop';

export default function ProductList() {
  const [list, setList] = useState<Product[] | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    products()
      .then(setList)
      .catch((e: Error) => setError(e.message));
  }, []);

  if (error) return <Text style={s.error}>{error}</Text>;
  if (!list) return <Text style={s.info}>Loading…</Text>;
  return (
    <FlatList
      data={list}
      keyExtractor={(u) => String(u.id)}
      renderItem={({ item }) => (
        <Link href={`/product/${item.id}`} asChild>
          <Pressable style={s.row} accessibilityRole="button">
            <View>
              <Text style={s.name}>{item.name}</Text>
              <Text style={s.price}>${item.price.toFixed(2)}</Text>
            </View>
          </Pressable>
        </Link>
      )}
    />
  );
}

const s = StyleSheet.create({
  row: { padding: 16, borderBottomWidth: 1, borderColor: '#e7e0d8', minHeight: 44 },
  name: { fontSize: 16, color: '#1c1917' },
  price: { fontSize: 14, color: '#57534e' },
  info: { padding: 16, color: '#57534e' },
  error: { padding: 16, color: '#be123c' },
});
