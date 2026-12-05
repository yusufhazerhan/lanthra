package scrub

import (
	"strings"
	"testing"
)

func TestTextMasks(t *testing.T) {
	cases := []struct{ in, want string }{
		{"mail ayse.yilmaz@example.com.tr bitti", "mail [e-posta] bitti"},
		{"TC 10000000146 geçersiz", "TC [tckn] geçersiz"},
		{"kart 4111 1111 1111 1111 reddedildi", "kart [kart] reddedildi"},
		{"kart 4111-1111-1111-1111", "kart [kart]"},
		{"IBAN TR33 0006 1005 1978 6457 8413 26 hatalı", "IBAN [iban] hatalı"},
		{"IBAN TR330006100519786457841326", "IBAN [iban]"},
		{"ara 0532 123 45 67 lütfen", "ara [telefon] lütfen"},
		{"tel +90 532 123 4567", "tel [telefon]"},
		{"call +1 415 555 2671 now", "call [telefon] now"},
		{"Invalid API key sk_live_51HxAbCdEfGhIjKlMn", "Invalid API key [anahtar]"},
		{"key AKIAIOSFODNN7EXAMPLE leaked", "key [anahtar] leaked"},
		{"Authorization: Bearer abc.def-ghi", "Authorization: Bearer [belirteç]"},
		{"token=abc123&x=1", "token=[gizli]&x=1"},
		{`{"password":"hunter2"}`, `{"password":"[gizli]"}`},
		{"sifre: gizli123", "sifre: [gizli]"},
		{"postgres://app:S3cr3t!@db.internal:5432/x", "postgres://app:[gizli]@db.internal:5432/x"},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIE\n-----END RSA PRIVATE KEY-----", "[özel anahtar]"},
		{"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig_part", "jwt [belirteç]"},
		{"lanthra lth_sec_9YcAj3uE85zl_mQV9t0E", "lanthra [anahtar]"},
	}
	for _, c := range cases {
		if got := Text(c.in); got != c.want {
			t.Errorf("Text(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

// Things that look like numbers or ids but are not personal data must survive: they are what
// makes an error readable and fingerprintable.
func TestTextLeavesOrdinaryValues(t *testing.T) {
	keep := []string{
		"trace 5b8efff798038103d269b633813fc60c span eee19b7ec3c1b174",
		"at handler (app/api/sepet/route.ts:44:13)",
		"took 1234567 ms at 2026-11-30T22:49:25.685+03:00",
		"order 12345678901 not found",     // 11 digits, TCKN checksum fails
		"amount 4111111111111112",         // Luhn fails
		"GET /api/urunler/5 200 in 133ms", // route + status + time
		"id 550e8400-e29b-41d4-a716-446655440000",
		"listening on 127.0.0.1:4400",
		"tokenizer failed at position 12", // word containing "token" without a value
	}
	for _, s := range keep {
		if got := Text(s); got != s {
			t.Errorf("Text(%q) changed it to %q", s, got)
		}
	}
}

func TestMessageEntropy(t *testing.T) {
	got := Message("bad credential Ab3dE7fG9hJ2kL4mN6pQ8rS0tU1vW3xY5z attempt")
	if !strings.Contains(got, "[olası anahtar]") {
		t.Errorf("mixed-case key not masked: %q", got)
	}
	hash := "commit 5b8efff798038103d269b633813fc60c5b8efff7 deployed"
	if got := Message(hash); got != hash {
		t.Errorf("lower-case hash masked: %q", got)
	}
}

func TestChecksums(t *testing.T) {
	if !ValidTCKN("10000000146") || ValidTCKN("10000000147") || ValidTCKN("01234567890") {
		t.Error("TCKN")
	}
	if !ValidLuhn("4111111111111111") || ValidLuhn("4111111111111112") {
		t.Error("Luhn")
	}
	if !ValidIBAN("TR330006100519786457841326") || ValidIBAN("TR330006100519786457841327") {
		t.Error("IBAN")
	}
}

func TestIP(t *testing.T) {
	cases := map[string]string{
		"203.0.113.77":            "203.0.113.0",
		"203.0.113.77:5000":       "203.0.113.0",
		"::ffff:203.0.113.77":     "203.0.113.0",
		"2001:db8:abcd:12:1::7":   "2001:db8:abcd::",
		"[2001:db8:abcd:12:1::7]": "2001:db8:abcd::",
		"not-an-ip":               Masked,
	}
	for in, want := range cases {
		if got := IP(in); got != want {
			t.Errorf("IP(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExtraRules(t *testing.T) {
	defer SetExtra(nil)
	if bad := SetExtra([]string{`MUSTERI-\d+`, `(`}); len(bad) != 1 {
		t.Fatalf("bad = %v", bad)
	}
	if got := Text("müşteri MUSTERI-4411 bulunamadı"); got != "müşteri [gizli] bulunamadı" {
		t.Errorf("extra rule: %q", got)
	}
}
