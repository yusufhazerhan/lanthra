package normalize

import "testing"

func TestSQLTarget(t *testing.T) {
	cases := map[string][2]string{
		"select kimlik, ad from urunler order by kimlik":   {"select", "urunler"},
		"SELECT stok FROM public.urunler WHERE kimlik = ?": {"select", "urunler"},
		`insert into "siparis_kalemleri" (a) values (?)`:   {"insert", "siparis_kalemleri"},
		"update sepet set adet = ? where kimlik = ?":       {"update", "sepet"},
		"delete from sepet_kalemleri where kimlik = ?":     {"delete", "sepet_kalemleri"},
		"with x as (select 1) select * from siparisler":    {"select", "siparisler"},
		"vacuum": {"", ""},
	}
	for q, want := range cases {
		op, table := sqlTarget(q)
		if op != want[0] || table != want[1] {
			t.Errorf("sqlTarget(%q) = %q, %q; want %q, %q", q, op, table, want[0], want[1])
		}
	}
}
