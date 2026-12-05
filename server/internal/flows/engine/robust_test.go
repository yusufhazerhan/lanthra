package engine

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

// F13.10: a huge trace and thousands of distinct routes neither crash the engine nor stall it.
func TestHugeTraceAndManyRoutes(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	ctx := context.Background()
	st := open(t)
	now := time.Now().UTC()
	clock := now.Add(10 * time.Second)
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock }}
	e.Reset(now.Add(-time.Minute))

	const big = "fffffffffffffffffffffffffffffff0"
	spans := []model.Span{span(big, "0000000000000001", "", now, model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/buyuk"})}
	for i := 2; i <= 5000; i++ {
		spans = append(spans, span(big, fmt.Sprintf("%016x", i), "0000000000000001", now,
			model.Span{Service: "web", Kind: model.KindClient, DBSystem: "postgresql", DBCollection: fmt.Sprintf("t%d", i%7), DBOperation: "select"}))
	}
	if err := st.Write(ctx, model.Batch{Spans: spans}); err != nil {
		t.Fatal(err)
	}
	var many []model.Span
	for i := 0; i < 2000; i++ {
		many = append(many, span(fmt.Sprintf("%032x", i+1), fmt.Sprintf("%016x", i+1), "", now,
			model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: fmt.Sprintf("/api/r%d", i)}))
	}
	if err := st.Write(ctx, model.Batch{Spans: many}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	n, err := e.Tick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2001 {
		t.Errorf("processed %d runs, want 2001", n)
	}
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("took %s", d)
	}
	flows, _ := st.Flows(ctx, "p", "yerel", clock)
	if len(flows) != 2001 {
		t.Errorf("flows = %d", len(flows))
	}
	t.Logf("2001 traces (one with 5000 spans) in %s", time.Since(start))
}
