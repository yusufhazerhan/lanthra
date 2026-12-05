package plain

import (
	"strings"
	"testing"
)

// The 12 error switches of the example app (F5) and the rule each must hit.
var switches = []struct {
	key  string
	in   Input
	want string // "" = must fall back to "unknown"
}{
	{"H1", Input{Kind: "hata", ErrorType: "TypeError", Message: "Cannot read properties of null (reading 'trim')", StepKind: "istek", StepTechnical: "GET /api/urunler/[id]"}, "bos_deger"},
	{"H2", Input{Kind: "hata", ErrorType: "Error", Message: `Veritabanı hatası (23505): duplicate key value violates unique constraint "siparisler_tekil_anahtar_key"`, StepKind: "istek", StepTechnical: "POST /api/siparis"}, "benzersizlik"},
	{"H3", Input{Kind: "hata", ErrorType: "TimeoutError", Message: "The operation was aborted due to timeout", StepKind: "dis", StepTechnical: "POST 127.0.0.1/odeme"}, "zaman_asimi"},
	{"H4", Input{Kind: "http", ErrorType: "HTTP 401", HTTPStatus: 401, StepKind: "istek", StepTechnical: "POST /api/siparis"}, "giris_gerekli"},
	{"H5", Input{Kind: "tarayici", ErrorType: "TypeError", Message: "Cannot read properties of undefined (reading 'adet')", StepKind: "ekran", Screen: "/urun/[id]"}, "bos_deger"},
	{"H6", Input{Kind: "hata", ErrorType: "Error", Message: "ODEME_SERVISI_URL tanımlı değil", StepKind: "istek", StepTechnical: "POST /api/siparis"}, "eksik_ayar"},
	{"H7", Input{Kind: "hata", ErrorType: "TypeError", Message: "fetch failed", StepKind: "veri", StepTechnical: "select urunler"}, "baglanti"},
	{"H8", Input{Kind: "tarayici", ErrorType: "Error", Message: "Sipariş özeti hesaplanamadı", StepKind: "ekran", Screen: "/siparisler"}, ""},
	{"H9", Input{Kind: "http", ErrorType: "HTTP 404", HTTPStatus: 404, StepKind: "istek", StepTechnical: "DELETE /api/sepet-kalemi/[id]"}, "adres_yok"},
	{"H10", Input{Kind: "hata", ErrorType: "SyntaxError", Message: "Expected double-quoted property name in JSON at position 20", StepKind: "istek", StepTechnical: "POST /api/siparis"}, "gecersiz_json"},
	{"H11", Input{Kind: "hata", ErrorType: "Error", Message: "Ödeme servisi 500 döndü", StepKind: "istek", StepTechnical: "POST /api/siparis",
		FailedSteps: []string{"istek|POST /api/siparis|500", "dis|127.0.0.1|500"}}, "dis_servis"},
	{"H12", Input{Kind: "hata", ErrorType: "TypeError", Message: "Cannot read properties of null (reading 'durum')", StepKind: "istek", StepTechnical: "POST /api/odeme/bildirim"}, "bos_deger"},
}

var technical = []string{"TypeError", "SyntaxError", "null", "undefined", "500", "404", "401", "JSON", "exception", "stack"}

func TestSwitchesMatchExpectedRules(t *testing.T) {
	for _, c := range switches {
		m, ok := Describe(c.in)
		if c.want == "" {
			if ok {
				t.Errorf("%s: matched %q, want unknown", c.key, m.ID)
			}
		} else if !ok || m.ID != c.want {
			t.Errorf("%s: matched %q (%v), want %q", c.key, m.ID, ok, c.want)
		}
		var mp *Match
		if ok {
			mp = &m
		}
		d := Render(mp, c.in)
		for _, tx := range []Text{d.TR, d.EN} {
			if tx.Title == "" || tx.What == "" {
				t.Errorf("%s: empty text %+v", c.key, tx)
			}
			if len([]rune(tx.Title)) > 60 && d.Known {
				t.Errorf("%s: title longer than 60: %q", c.key, tx.Title)
			}
			for _, w := range technical {
				if d.Known && strings.Contains(tx.Title, w) {
					t.Errorf("%s: title has technical term %q: %q", c.key, w, tx.Title)
				}
			}
			if strings.Contains(tx.What+tx.Cause+tx.Hint, "{") {
				t.Errorf("%s: unfilled placeholder: %+v", c.key, tx)
			}
		}
	}
}

// Unknown errors: no invented cause. The raw message is app text, so it stays out of the plain
// texts (they reach agents unfenced) and lives only in the technical details (F13.7).
func TestUnknownErrorIsHonest(t *testing.T) {
	in := Input{Kind: "tarayici", ErrorType: "Error", Message: "Sipariş özeti hesaplanamadı", StepKind: "ekran", Screen: "/siparisler"}
	d := Render(nil, in)
	if d.Known || d.Confidence != "tanimsiz" {
		t.Fatalf("unknown marked known: %+v", d)
	}
	if strings.Contains(d.TR.What+d.EN.What, "Sipariş özeti hesaplanamadı") || !strings.Contains(d.TR.What, "teknik ayrıntılarda") || !strings.Contains(d.TR.Cause, "tanımıyorum") {
		t.Errorf("TR fallback = %+v", d.TR)
	}
	if d.TR.Title != "/siparisler ekranı sırasında beklenmeyen bir hata" {
		t.Errorf("TR title = %q", d.TR.Title)
	}
	if !strings.Contains(d.EN.Cause, "don't recognise") {
		t.Errorf("EN fallback = %+v", d.EN)
	}
}

func TestRenderedTextsReadNaturally(t *testing.T) {
	in := switches[1].in // H2
	m, _ := Describe(in)
	d := Render(&m, in)
	if d.TR.What != `"siparis" isteği (POST /api/siparis) sırasında veritabanı, zaten var olan bir kaydı tekrar eklemeyi reddetti.` {
		t.Errorf("TR what = %q", d.TR.What)
	}
	if !strings.Contains(d.TR.Hint, "(siparisler_tekil_anahtar_key)") {
		t.Errorf("TR hint missing constraint: %q", d.TR.Hint)
	}
	in = switches[10].in // H11
	m, _ = Describe(in)
	d = Render(&m, in)
	if d.EN.What != `During the "siparis" request (POST /api/siparis), the "127.0.0.1" service returned an error and the action could not finish.` {
		t.Errorf("EN what = %q", d.EN.What)
	}
	in = switches[2].in // H3, place starts the sentence
	m, _ = Describe(in)
	d = Render(&m, in)
	if d.TR.What != `"127.0.0.1" servisine yapılan çağrı beklenen süre içinde yanıt vermedi ve kesildi.` {
		t.Errorf("TR what = %q", d.TR.What)
	}
}

func TestPlaces(t *testing.T) {
	for _, c := range []struct{ kind, tech, screen, tr, en string }{
		{"veri", "select urunler", "", `"urunler" tablosunun okunması`, `reading the "urunler" table`},
		{"veri", "rpc rpc/yavas_urunler", "", `"yavas_urunler" veritabanı işlevinin çağrılması`, `calling the "yavas_urunler" database function`},
		{"istek", "POST /api/odeme/bildirim", "", `"odeme/bildirim" isteği (POST /api/odeme/bildirim)`, `the "odeme/bildirim" request (POST /api/odeme/bildirim)`},
		{"istek", "GET /api/urunler/[id]", "", `"urunler" isteği (GET /api/urunler/[id])`, `the "urunler" request (GET /api/urunler/[id])`},
		{"ekran", "/odeme", "/odeme", "/odeme ekranı", "the /odeme screen"},
	} {
		if got := PlaceTR(c.kind, c.tech, c.screen); got != c.tr {
			t.Errorf("PlaceTR(%s %s) = %q, want %q", c.kind, c.tech, got, c.tr)
		}
		if got := PlaceEN(c.kind, c.tech, c.screen); got != c.en {
			t.Errorf("PlaceEN(%s %s) = %q, want %q", c.kind, c.tech, got, c.en)
		}
	}
}

func TestCapitalizeIsLanguageAware(t *testing.T) {
	if capitalize("istek", "tr") != "İstek" || capitalize("it works", "en") != "It works" {
		t.Error("capitalize")
	}
}
