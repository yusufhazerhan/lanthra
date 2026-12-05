// S2 ve S3 (mobil): ürün detayı ve sepete ekleme.
import { useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { acikMi, sepeteEkle, type Urun, urun } from '../../lib/dukkan';

function fiyatYazisi(u: Urun): string {
  // M1: fiyat yanlış alandan okunur; alan yok, ekran çöker.
  if (acikMi('M1')) {
    const yanlis = u as unknown as { fiyatBilgisi: { tutar: number } };
    return `${yanlis.fiyatBilgisi.tutar.toFixed(2)} TL`;
  }
  return `${u.fiyat.toFixed(2)} TL`;
}

export default function Detay() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const [u, setU] = useState<Urun | null>(null);
  const [mesaj, setMesaj] = useState('');

  useEffect(() => {
    urun(id)
      .then(setU)
      .catch((e: Error) => setMesaj(e.message));
  }, [id]);

  if (!u) return <Text style={s.bilgi}>{mesaj || 'Yükleniyor…'}</Text>;
  return (
    <View style={s.kutu}>
      <Text style={s.ad}>{u.ad}</Text>
      <Text style={s.fiyat}>{fiyatYazisi(u)}</Text>
      <Pressable
        style={s.dugme}
        accessibilityRole="button"
        onPress={() => {
          // M2 açıkken bu söz reddedilir ve yakalanmaz (bilerek).
          sepeteEkle(u.kimlik).then(setMesaj);
        }}
      >
        <Text style={s.dugmeYazi}>Sepete ekle</Text>
      </Pressable>
      {mesaj ? <Text style={s.bilgi}>{mesaj}</Text> : null}
    </View>
  );
}

const s = StyleSheet.create({
  kutu: { padding: 16, gap: 12 },
  ad: { fontSize: 20, color: '#1c1917' },
  fiyat: { fontSize: 16, color: '#57534e' },
  dugme: { backgroundColor: '#c2410c', padding: 14, borderRadius: 8, minHeight: 44 },
  dugmeYazi: { color: '#ffffff', fontSize: 16, textAlign: 'center' },
  bilgi: { padding: 16, color: '#57534e' },
});
