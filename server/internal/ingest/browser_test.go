package ingest

import (
	"strings"
	"testing"
	"time"
)

func TestBrowserBatchLinksActionFetchAndError(t *testing.T) {
	trace := "0123456789abcdef0123456789abcdef"
	p := BrowserPayload{
		Project: "kucuk-dukkan", Session: "abcd1234abcd1234",
		Events: []BrowserEvent{
			{Type: "action", TS: 1_764_000_000_000, Dur: 120, Route: "/urun/[id]", Path: "/urun/5",
				TraceID: trace, SpanID: "1111111111111111", Label: "Sepete ekle", Target: "click:button"},
			{Type: "fetch", TS: 1_764_000_000_010, Dur: 90, Route: "/urun/[id]", TraceID: trace,
				SpanID: "2222222222222222", ParentSpanID: "1111111111111111", Method: "post",
				URL: "http://localhost:3000/api/sepet?debug=1", Status: 401},
			{Type: "error", TS: 1_764_000_000_020, Route: "/urun/[id]", TraceID: trace, SpanID: "1111111111111111",
				Name: "TypeError", Message: "x is undefined for deniz@example.test", Stack: "TypeError: ...\n at a.js:1:2"},
			{Type: "fetch", TS: 0, URL: "http://x"}, // no timestamp: dropped
			{Type: "bilinmeyen", TS: 1},             // unknown type: dropped
		},
	}
	b := BrowserBatch(p, "varsayilan", "yerel", time.Unix(0, 0))
	if len(b.Spans) != 2 || len(b.Exceptions) != 1 {
		t.Fatalf("spans=%d exceptions=%d", len(b.Spans), len(b.Exceptions))
	}
	action, fetch := b.Spans[0], b.Spans[1]
	if action.Name != "Sepete ekle" || action.Attrs["lanthra.screen"] != "/urun/[id]" || action.TraceID != trace || action.ParentSpanID != "" {
		t.Errorf("action = %+v", action)
	}
	if fetch.ParentSpanID != action.SpanID || fetch.HTTPMethod != "POST" || fetch.URLPath != "/api/sepet" ||
		fetch.URLQuery != "debug=?" || fetch.HTTPStatus != 401 || fetch.ServerAddress != "localhost" || fetch.DurationUS != 90_000 {
		t.Errorf("fetch = %+v", fetch)
	}
	ex := b.Exceptions[0]
	if ex.Source != "browser" || ex.TraceID != trace || ex.Message != "x is undefined for [e-posta]" {
		t.Errorf("exception = %+v", ex)
	}
	if b.Services[0].Service != "kucuk-dukkan-browser" || b.Services[0].Stack != "browser" {
		t.Errorf("service = %+v", b.Services[0])
	}
}

func TestBrowserBatchReplacesInvalidIDs(t *testing.T) {
	b := BrowserBatch(BrowserPayload{Events: []BrowserEvent{{Type: "page", TS: 1_764_000_000_000, TraceID: "zz", SpanID: "kısa"}}},
		"p", "yerel", time.Unix(0, 0))
	if len(b.Spans) != 1 || !trace32.MatchString(b.Spans[0].TraceID) || !span16.MatchString(b.Spans[0].SpanID) {
		t.Fatalf("ids not replaced: %+v", b.Spans)
	}
	if b.Spans[0].ProjectID != "p" {
		t.Errorf("default project not applied")
	}
}

// A phone sends the same events with its SDK and platform; they land on the client side of the
// same trace, named as mobile (docs/06).
func TestMobileBatch(t *testing.T) {
	p := BrowserPayload{
		Project: "dukkan", SDK: "@lanthra/react-native", Platform: "Android", OSVersion: "14", AppVersion: "1.2.0",
		Session: "s1",
		Events: []BrowserEvent{
			{Type: "action", TS: 1.7e12, TraceID: strings.Repeat("a", 32), SpanID: strings.Repeat("b", 16), Label: "Sepete ekle", Target: "touch:Pressable", Route: "/urun/[id]"},
			{Type: "error", TS: 1.7e12, Name: "TypeError", Message: "x", Stack: "at f (address at /x/index.android.bundle:1:2)"},
		},
	}
	b := BrowserBatch(p, "def", "yerel", time.Now())
	if len(b.Services) != 1 || b.Services[0].Service != "dukkan-mobile" || b.Services[0].SDKName != "@lanthra/react-native" || b.Services[0].Stack != "browser" {
		t.Fatalf("service = %+v", b.Services)
	}
	if len(b.Spans) != 1 || b.Spans[0].Attrs["os.type"] != "android" || b.Spans[0].Attrs["os.version"] != "14" ||
		b.Spans[0].Attrs["service.version"] != "1.2.0" || b.Spans[0].Attrs["otel.scope"] != "@lanthra/react-native" {
		t.Fatalf("span = %+v", b.Spans)
	}
	if len(b.Exceptions) != 1 || b.Exceptions[0].Source != "browser" {
		t.Fatalf("exceptions = %+v", b.Exceptions)
	}
	// An unknown SDK name is the browser package, not whatever the sender claims.
	p.SDK = "evil"
	if b := BrowserBatch(p, "def", "yerel", time.Now()); b.Services[0].SDKName != "@lanthra/browser" || b.Spans[0].Attrs["os.type"] != "" {
		t.Errorf("unknown sdk = %+v", b.Services[0])
	}
}
