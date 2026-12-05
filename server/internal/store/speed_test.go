package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
)

// Known distribution (docs/16, F8 acceptance): 100 runs of 1..100 ms.
func TestFlowPercentilesFromKnownDistribution(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	now := time.Now()
	for i := 1; i <= 100; i++ {
		r := flows.Run{ProjectID: "p", Env: "canli", TraceID: fmt.Sprintf("%032x", i), FlowID: "f", ShapeID: "s",
			TriggerKind: "istek", TriggerKey: "GET /x", Name: "GET /x", Start: now.Add(-time.Duration(i) * time.Minute),
			DurationUS: int64(i) * 1000, Outcome: "tamam", FailedSeq: -1, Weight: 1,
			Steps: []flows.Step{{Seq: 0, Parent: -1, Key: "istek|web|GET /x", Kind: "istek", Technical: "GET /x", Repeat: 1, DurationUS: int64(i) * 1000}}}
		if err := s.SaveFlowRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.Flow(ctx, "p", "canli", "f", now)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got, want int64) {
		if got < want-2000 || got > want+2000 {
			t.Errorf("%s = %d µs, want about %d", name, got, want)
		}
	}
	check("p50", d.P50US, 50_000)
	check("p75", d.P75US, 75_000)
	check("p95", d.P95US, 95_000)
	if d.Speed != "hizli" {
		t.Errorf("speed = %s", d.Speed)
	}
	p75, n, err := s.StepPercentile(ctx, "p", "canli", "f", "s", 0, 75, now.Add(-24*time.Hour))
	if err != nil || n != 100 {
		t.Fatalf("step p75: %d %v", n, err)
	}
	check("step p75", p75, 75_000)
}
