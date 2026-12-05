// Command lanthra-yuk is the load generator for F12.26/F13 (docs/16 §6): it sends realistic OTLP
// traces (request → query → external call, a few routes, some errors) at a fixed span rate and
// reports what the server accepted. Development tool; not shipped.
//
//	go run ./cmd/lanthra-yuk -url http://localhost:4400 -rate 2000 -for 2m
package main

import (
	"bytes"
	"crypto/rand"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func id(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func str(k, v string) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: v}}}
}

func num(k string, v int64) *common.KeyValue {
	return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_IntValue{IntValue: v}}}
}

var routes = []string{"/api/urunler", "/api/urunler/[id]", "/api/sepet", "/api/siparis", "/api/siparisler"}

// trace builds one 3-span trace; every 50th fails.
func trace(i int, now time.Time) []*tracepb.Span {
	tid := id(16)
	root, q, ext := id(8), id(8), id(8)
	route := routes[i%len(routes)]
	start := uint64(now.UnixNano())
	status := int64(200)
	st := &tracepb.Status{}
	if i%50 == 0 {
		status, st = 500, &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR, Message: "boom"}
	}
	return []*tracepb.Span{
		{TraceId: tid, SpanId: root, Name: "GET " + route, Kind: tracepb.Span_SPAN_KIND_SERVER,
			StartTimeUnixNano: start, EndTimeUnixNano: start + 40e6, Status: st,
			Attributes: []*common.KeyValue{str("http.request.method", "GET"), str("http.route", route), num("http.response.status_code", status)}},
		{TraceId: tid, SpanId: q, ParentSpanId: root, Name: "select", Kind: tracepb.Span_SPAN_KIND_CLIENT,
			StartTimeUnixNano: start + 2e6, EndTimeUnixNano: start + 12e6,
			Attributes: []*common.KeyValue{str("db.system", "postgresql"), str("db.query.text", "select * from urunler where kimlik = 5")}},
		{TraceId: tid, SpanId: ext, ParentSpanId: root, Name: "POST", Kind: tracepb.Span_SPAN_KIND_CLIENT,
			StartTimeUnixNano: start + 13e6, EndTimeUnixNano: start + 30e6,
			Attributes: []*common.KeyValue{str("http.request.method", "POST"), str("url.full", "http://odeme.local/odeme"), num("http.response.status_code", 200)}},
	}
}

func main() {
	url := flag.String("url", "http://localhost:4400", "Lanthra server")
	rate := flag.Int("rate", 2000, "spans per second")
	dur := flag.Duration("for", time.Minute, "duration")
	batch := flag.Int("batch", 99, "spans per request (multiple of 3)")
	key := flag.String("key", "", "secret ingest key (server mode)")
	flag.Parse()

	var sent, accepted, retry, failed atomic.Int64
	client := &http.Client{Timeout: 10 * time.Second}
	reqs := make(chan []byte, 64)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for body := range reqs {
				r, _ := http.NewRequest(http.MethodPost, *url+"/v1/traces", bytes.NewReader(body))
				r.Header.Set("Content-Type", "application/x-protobuf")
				if *key != "" {
					r.Header.Set("x-lanthra-key", *key)
				}
				resp, err := client.Do(r)
				n := int64(*batch)
				switch {
				case err != nil:
					failed.Add(n)
				case resp.StatusCode == 200:
					accepted.Add(n)
				case resp.StatusCode == 429 || resp.StatusCode == 503:
					retry.Add(n)
				default:
					failed.Add(n)
				}
				if resp != nil {
					resp.Body.Close()
				}
			}
		}()
	}

	perSec := *rate / *batch
	if perSec < 1 {
		perSec = 1
	}
	tick := time.NewTicker(time.Second / time.Duration(perSec))
	end := time.Now().Add(*dur)
	i := 0
	start := time.Now()
	for now := range tick.C {
		if now.After(end) {
			break
		}
		var spans []*tracepb.Span
		for len(spans) < *batch {
			spans = append(spans, trace(i, now)...)
			i++
		}
		body, _ := proto.Marshal(&coltrace.ExportTraceServiceRequest{ResourceSpans: []*tracepb.ResourceSpans{{
			Resource:   &resource.Resource{Attributes: []*common.KeyValue{str("service.name", "yuk-next"), str("lanthra.project", "yuk")}},
			ScopeSpans: []*tracepb.ScopeSpans{{Spans: spans}},
		}}})
		sent.Add(int64(len(spans)))
		select {
		case reqs <- body:
		default:
			failed.Add(int64(len(spans))) // the generator itself fell behind
		}
	}
	tick.Stop()
	close(reqs)
	wg.Wait()
	el := time.Since(start).Seconds()
	fmt.Printf("sent %d spans in %.0fs (%.0f/s): accepted %d, asked to retry %d, failed %d\n",
		sent.Load(), el, float64(sent.Load())/el, accepted.Load(), retry.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
