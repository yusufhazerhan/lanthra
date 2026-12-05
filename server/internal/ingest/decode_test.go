package ingest

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

const otlpJSON = `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"json-deneme"}}]},
"scopeSpans":[{"scope":{"name":"elle"},"spans":[{"traceId":"0102030405060708090a0b0c0d0e0f10","spanId":"0102030405060708",
"parentSpanId":"","name":"json span","kind":2,"startTimeUnixNano":"1764000000000000000","endTimeUnixNano":"1764000000050000000",
"attributes":[{"key":"http.request.method","value":{"stringValue":"GET"}}]}]}]}]}`

// R53: OTLP/JSON ids are hex; they must not be read as base64.
func TestJSONHexIDsDecodeCorrectly(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/traces", strings.NewReader(otlpJSON))
	r.Header.Set("Content-Type", "application/json")
	m := &coltrace.ExportTraceServiceRequest{}
	enc, err := Decode(r, m, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	s := m.ResourceSpans[0].ScopeSpans[0].Spans[0]
	if enc != JSON || hex.EncodeToString(s.TraceId) != "0102030405060708090a0b0c0d0e0f10" || hex.EncodeToString(s.SpanId) != "0102030405060708" {
		t.Fatalf("enc=%s trace=%x span=%x", enc, s.TraceId, s.SpanId)
	}
	if len(s.ParentSpanId) != 0 {
		t.Errorf("empty parent should stay empty, got %x", s.ParentSpanId)
	}
}

func TestProtobufAndJSONGiveTheSameMessage(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/traces", strings.NewReader(otlpJSON))
	r.Header.Set("Content-Type", "application/json")
	fromJSON := &coltrace.ExportTraceServiceRequest{}
	if _, err := Decode(r, fromJSON, 1<<20); err != nil {
		t.Fatal(err)
	}
	raw, _ := proto.Marshal(fromJSON)
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write(raw)
	_ = w.Close()
	r2 := httptest.NewRequest("POST", "/v1/traces", &gz)
	r2.Header.Set("Content-Type", "application/x-protobuf")
	r2.Header.Set("Content-Encoding", "gzip")
	fromPB := &coltrace.ExportTraceServiceRequest{}
	enc, err := Decode(r2, fromPB, 1<<20)
	if err != nil || enc != Protobuf {
		t.Fatalf("enc=%s err=%v", enc, err)
	}
	if !proto.Equal(fromJSON, fromPB) {
		t.Fatal("protobuf (gzip) and JSON decode differ")
	}
}

func TestBadHexIDIsRejected(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/traces", strings.NewReader(strings.Replace(otlpJSON, "0102030405060708090a0b0c0d0e0f10", "AQIDBAUGBwgJCgsMDQ4PEA==", 1)))
	r.Header.Set("Content-Type", "application/json")
	if _, err := Decode(r, &coltrace.ExportTraceServiceRequest{}, 1<<20); err == nil {
		t.Fatal("base64 id should be rejected, not silently accepted")
	}
}

func TestBodyLimit(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/traces", strings.NewReader(otlpJSON))
	r.Header.Set("Content-Type", "application/json")
	if _, err := Decode(r, &coltrace.ExportTraceServiceRequest{}, 10); err != ErrTooLarge {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
