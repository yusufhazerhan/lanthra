// S1 (mobil): ürün listesi. Bir ürüne dokunmak detayını açar.
import { Link } from 'expo-router';
import { useEffect, useState } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { type Urun, urunler } from '../lib/dukkan';

export default function Liste() {
  const [liste, setListe] = useState<Urun[] | null>(null);
  const [hata, setHata] = useState('');

  useEffect(() => {
    urunler()
      .then(setListe)
      .catch((e: Error) => setHata(e.message));
  }, []);

  if (hata) return <Text style={s.hata}>{hata}</Text>;
  if (!liste) return <Text style={s.bilgi}>Yükleniyor…</Text>;
  return (
    <FlatList
      data={liste}
      keyExtractor={(u) => String(u.kimlik)}
      renderItem={({ item }) => (
        <Link href={`/urun/${item.kimlik}`} asChild>
          <Pressable style={s.satir} accessibilityRole="button">
            <View>
              <Text style={s.ad}>{item.ad}</Text>
              <Text style={s.fiyat}>{item.fiyat} TL</Text>
            </View>
          </Pressable>
        </Link>
      )}
    />
  );
}

const s = StyleSheet.create({
  satir: { padding: 16, borderBottomWidth: 1, borderColor: '#e7e0d8', minHeight: 44 },
  ad: { fontSize: 16, color: '#1c1917' },
  fiyat: { fontSize: 14, color: '#57534e' },
  bilgi: { padding: 16, color: '#57534e' },
  hata: { padding: 16, color: '#be123c' },
});
