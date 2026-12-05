package normalize

import (
	"testing"
	"time"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

func kv(k, v string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: k, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}}
}

func kvInt(k string, v int64) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: k, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: v}}}
}

func req(kind tracepb.Span_SpanKind, attrs ...*commonpb.KeyValue) *coltrace.ExportTraceServiceRequest {
	return &coltrace.ExportTraceServiceRequest{ResourceSpans: []*tracepb.ResourceSpans{{
		Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{kv("service.name", "kucuk-dukkan-next")}},
		ScopeSpans: []*tracepb.ScopeSpans{{
			Scope: &commonpb.InstrumentationScope{Name: "deneme"},
			Spans: []*tracepb.Span{{
				TraceId:           []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
				SpanId:            []byte{1, 2, 3, 4, 5, 6, 7, 8},
				Name:              "GET /api/urunler/[id]",
				Kind:              kind,
				StartTimeUnixNano: 1_764_000_000_000_000_000,
				EndTimeUnixNano:   1_764_000_000_050_000_000,
				Attributes:        attrs,
			}},
		}},
	}}}
}

var opts = Options{DefaultProject: "p", DefaultEnv: "yerel", Now: func() time.Time { return time.Unix(0, 0) }}

// The core F1 acceptance check: old and new attribute names land in the same fields.
func TestOldAndNewHTTPNamesNormalizeTheSame(t *testing.T) {
	old := Traces(req(tracepb.Span_SPAN_KIND_SERVER,
		kv("http.method", "get"), kvInt("http.status_code", 500), kv("http.route", "/api/urunler/[id]"),
		kv("http.target", "/api/urunler/5?debug=1")), opts).Spans[0]
	yeni := Traces(req(tracepb.Span_SPAN_KIND_SERVER,
		kv("http.request.method", "GET"), kvInt("http.response.status_code", 500), kv("http.route", "/api/urunler/[id]"),
		kv("url.path", "/api/urunler/5"), kv("url.query", "debug=1")), opts).Spans[0]

	for _, c := range []struct {
		name     string
		old, new any
		want     any
	}{
		{"method", old.HTTPMethod, yeni.HTTPMethod, "GET"},
		{"status", old.HTTPStatus, yeni.HTTPStatus, 500},
		{"route", old.HTTPRoute, yeni.HTTPRoute, "/api/urunler/[id]"},
		{"path", old.URLPath, yeni.URLPath, "/api/urunler/5"},
		{"query", old.URLQuery, yeni.URLQuery, "debug=?"},
	} {
		if c.old != c.want || c.new != c.want {
			t.Errorf("%s: old=%v new=%v want=%v", c.name, c.old, c.new, c.want)
		}
	}
	if _, ok := old.Attrs["http.method"]; ok {
		t.Error("consumed attribute repeated in Attrs")
	}
	if old.DurationUS != 50_000 {
		t.Errorf("duration = %d µs", old.DurationUS)
	}
	if old.TraceID != "0102030405060708090a0b0c0d0e0f10" || old.SpanID != "0102030405060708" {
		t.Errorf("ids = %s %s", old.TraceID, old.SpanID)
	}
}

func TestOldAndNewDBNamesNormalizeTheSame(t *testing.T) {
	old := Traces(req(tracepb.Span_SPAN_KIND_CLIENT,
		kv("db.system", "postgresql"), kv("db.name", "dukkan"), kv("db.sql.table", "urunler"),
		kv("db.operation", "SELECT"), kv("db.statement", "SELECT * FROM urunler WHERE kimlik = 5")), opts).Spans[0]
	yeni := Traces(req(tracepb.Span_SPAN_KIND_CLIENT,
		kv("db.system.name", "postgresql"), kv("db.namespace", "dukkan"), kv("db.collection.name", "urunler"),
		kv("db.operation.name", "SELECT"), kv("db.query.text", "SELECT * FROM urunler WHERE kimlik = 7")), opts).Spans[0]
	if old.DBSystem != "postgresql" || old.DBNamespace != "dukkan" || old.DBCollection != "urunler" || old.DBOperation != "SELECT" {
		t.Errorf("old db fields: %+v", old)
	}
	if old.DBQuery != "SELECT * FROM urunler WHERE kimlik = ?" {
		t.Errorf("query not scrubbed: %q", old.DBQuery)
	}
	if old.DBQueryHash == "" || old.DBQueryHash != yeni.DBQueryHash {
		t.Errorf("same query shape should hash equal: %q vs %q", old.DBQueryHash, yeni.DBQueryHash)
	}
}

// F0.18: supabase-js calls arrive as plain fetch client spans.
func TestSupabaseRESTBecomesDataStep(t *testing.T) {
	for _, c := range []struct {
		method, url, coll, op string
	}{
		{"GET", "http://127.0.0.1:54321/rest/v1/urunler?select=*&kimlik=eq.1", "urunler", "select"},
		{"POST", "http://127.0.0.1:54321/rest/v1/siparisler?select=kimlik", "siparisler", "insert"},
		{"DELETE", "http://127.0.0.1:54321/rest/v1/sepet_kalemleri?kimlik=eq.3", "sepet_kalemleri", "delete"},
		{"POST", "http://127.0.0.1:54321/rest/v1/rpc/yavas_urunler", "rpc/yavas_urunler", "rpc"},
	} {
		sp := Traces(req(tracepb.Span_SPAN_KIND_CLIENT, kv("http.method", c.method), kv("http.url", c.url)), opts).Spans[0]
		if sp.DBSystem != "supabase" || sp.DBCollection != c.coll || sp.DBOperation != c.op {
			t.Errorf("%s %s → %q %q %q", c.method, c.url, sp.DBSystem, sp.DBCollection, sp.DBOperation)
		}
		if sp.ServerAddress != "127.0.0.1" {
			t.Errorf("server address = %q", sp.ServerAddress)
		}
	}
}

func TestSecretsAreNotStored(t *testing.T) {
	sp := Traces(req(tracepb.Span_SPAN_KIND_SERVER,
		kv("http.request.header.authorization", "Bearer abc"), kv("http.request.header.cookie", "kd_oturum=1.x"),
		kv("enduser.email_note", "deniz@example.test")), opts).Spans[0]
	if _, ok := sp.Attrs["http.request.header.authorization"]; ok {
		t.Error("authorization header stored")
	}
	if _, ok := sp.Attrs["http.request.header.cookie"]; ok {
		t.Error("cookie header stored")
	}
	if sp.Attrs["enduser.email_note"] != "[e-posta]" {
		t.Errorf("email not masked: %q", sp.Attrs["enduser.email_note"])
	}
}

func TestExceptionEventsAreExtracted(t *testing.T) {
	r := req(tracepb.Span_SPAN_KIND_INTERNAL)
	r.ResourceSpans[0].ScopeSpans[0].Spans[0].Events = []*tracepb.Span_Event{{
		Name:         "exception",
		TimeUnixNano: 1_764_000_000_010_000_000,
		Attributes: []*commonpb.KeyValue{
			kv("exception.type", "TypeError"),
			kv("exception.message", "Cannot read properties of null (reading 'trim')"),
			kv("exception.stacktrace", "TypeError: ...\n    at GET (chunk.js:91:210)"),
		},
	}}
	b := Traces(r, opts)
	if len(b.Exceptions) != 1 {
		t.Fatalf("exceptions = %d", len(b.Exceptions))
	}
	e := b.Exceptions[0]
	if e.Type != "TypeError" || e.Source != "span_event" || e.TraceID != b.Spans[0].TraceID || len(e.ExceptionID) != 32 {
		t.Errorf("exception = %+v", e)
	}
}

// Next.js reports err.code as exception.type; the class name comes from the stack instead.
func TestNumericExceptionTypeUsesStackName(t *testing.T) {
	for _, c := range []struct{ typ, stack, want string }{
		{"23505", "Error: Veritabanı hatası (23505): duplicate key\n    at x (a.ts:1:1)", "Error"},
		{"23", "Error [TimeoutError]: The operation was aborted due to timeout\n    at y", "TimeoutError"},
		{"TypeError", "TypeError: x", "TypeError"},
		{"", "", "Error"},
		{"42", "garbage", "42"},
	} {
		if got := exceptionType(c.typ, c.stack); got != c.want {
			t.Errorf("exceptionType(%q) = %q, want %q", c.typ, got, c.want)
		}
	}
}

func TestProjectAndEnvFromResource(t *testing.T) {
	r := req(tracepb.Span_SPAN_KIND_SERVER)
	r.ResourceSpans[0].Resource.Attributes = append(r.ResourceSpans[0].Resource.Attributes,
		kv("lanthra.project", "kucuk-dukkan"), kv("deployment.environment.name", "canli"))
	b := Traces(r, opts)
	if b.Spans[0].ProjectID != "kucuk-dukkan" || b.Spans[0].Env != "canli" {
		t.Errorf("project/env = %s/%s", b.Spans[0].ProjectID, b.Spans[0].Env)
	}
	if len(b.Services) != 1 || b.Services[0].Service != "kucuk-dukkan-next" {
		t.Errorf("services = %+v", b.Services)
	}
}
