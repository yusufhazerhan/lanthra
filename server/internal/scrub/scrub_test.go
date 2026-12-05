package scrub

import "testing"

func TestQueryMasksValuesKeepsSortedKeys(t *testing.T) {
	got := Query("select=*&kimlik=eq.1&eposta=deniz@example.test")
	want := "eposta=?&kimlik=?&select=?"
	if got != want {
		t.Fatalf("Query = %q, want %q", got, want)
	}
}

func TestSplitURLSupabase(t *testing.T) {
	p, q := SplitURL("http://127.0.0.1:54321/rest/v1/urunler?select=*&kimlik=eq.1")
	if p != "/rest/v1/urunler" || q != "kimlik=?&select=?" {
		t.Fatalf("SplitURL = %q %q", p, q)
	}
}

func TestDropAttr(t *testing.T) {
	for _, k := range []string{"http.request.header.authorization", "http.request.header.cookie", "user.password", "api_key"} {
		if !DropAttr(k) {
			t.Errorf("%s should be dropped", k)
		}
	}
	for _, k := range []string{"http.request.header.content-type", "http.route", "next.route"} {
		if DropAttr(k) {
			t.Errorf("%s should be kept", k)
		}
	}
}

func TestSQL(t *testing.T) {
	got := SQL("SELECT * FROM users WHERE email = 'a@b.c' AND id IN (1, 2, 3) LIMIT 10")
	want := "SELECT * FROM users WHERE email = ? AND id IN (?) LIMIT ?"
	if got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
}

func TestNameMasksURLQueryInSpanName(t *testing.T) {
	for in, want := range map[string]string{
		"fetch GET http://127.0.0.1:54321/rest/v1/kullanicilar?select=kimlik&eposta=eq.deniz@kucukdukkan.test": "fetch GET http://127.0.0.1:54321/rest/v1/kullanicilar?eposta=?&select=?",
		"GET /api/ara?q=gizli":     "GET /api/ara?q=?",
		"Neden? Bilinmiyor":        "Neden? Bilinmiyor",
		"GET /api/urunler/[id]":    "GET /api/urunler/[id]",
		"POST /odeme?senaryo=H3 x": "POST /odeme?senaryo=? x",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestText(t *testing.T) {
	got := Text("user deniz@example.test failed with Bearer abc.def-123")
	want := "user [e-posta] failed with Bearer [belirteç]"
	if got != want {
		t.Fatalf("Text = %q, want %q", got, want)
	}
}
