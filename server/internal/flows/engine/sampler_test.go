package engine

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// request writes one server trace: GET /api/urunler with a data step (or a second one for a
// different shape), optionally failing or slow.
func request(t *testing.T, st *store.SQLite, n int, at time.Time, mod func(*model.Span), extraStep bool) string {
	t.Helper()
	tr := fmt.Sprintf("%032x", n+1)
	root := span(tr, fmt.Sprintf("%016x", n*10+1), "", at, model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/urunler", HTTPStatus: 200})
	if mod != nil {
		mod(&root)
	}
	spans := []model.Span{root,
		span(tr, fmt.Sprintf("%016x", n*10+2), root.SpanID, at, model.Span{Service: "web", Kind: model.KindClient, DBSystem: "supabase", DBCollection: "urunler", DBOperation: "select"}),
	}
	if extraStep {
		spans = append(spans, span(tr, fmt.Sprintf("%016x", n*10+3), root.SpanID, at, model.Span{Service: "web", Kind: model.KindClient, DBSystem: "supabase", DBCollection: "stok", DBOperation: "select"}))
	}
	if err := st.Write(context.Background(), model.Batch{Spans: spans}); err != nil {
		t.Fatal(err)
	}
	return tr
}

func countTracesWithSpans(t *testing.T, st *store.SQLite) int {
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(DISTINCT trace_id) FROM spans`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTailSamplingKeepsWhatMattersAndCountsEverything(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	hour := time.Now().UTC().Truncate(time.Hour)
	if time.Since(hour) < 10*time.Minute { // stay inside one hour and inside the last day
		hour = hour.Add(-time.Hour)
	}
	clock := hour.Add(50 * time.Minute)
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock },
		Sampling: Sampling{Enabled: true, BaseRate: 1e-9, Floor: 10}}
	e.Reset(hour.Add(-time.Minute))

	var ordinary []string
	for i := 0; i < 40; i++ {
		ordinary = append(ordinary, request(t, st, i, hour.Add(time.Duration(i)*time.Second), nil, false))
	}
	failing := request(t, st, 100, hour.Add(2*time.Minute), func(s *model.Span) { s.HTTPStatus = 500; s.Status = model.StatusError }, false)
	slow := request(t, st, 101, hour.Add(3*time.Minute), func(s *model.Span) { s.DurationUS = 5_000_000 }, false)
	variant := request(t, st, 102, hour.Add(4*time.Minute), nil, true)

	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := countTracesWithSpans(t, st); got != 43 {
		t.Fatalf("before the decision window nothing is dropped: %d traces", got)
	}
	clock = clock.Add(31 * time.Second)
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	rows, _ := st.DB().Query(`SELECT DISTINCT trace_id FROM spans`)
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		kept[id] = true
	}
	rows.Close()
	for i, tr := range ordinary {
		if want := i < 10; kept[tr] != want {
			t.Errorf("ordinary run %d kept=%v, want %v (hourly floor of 10)", i, kept[tr], want)
		}
	}
	for name, tr := range map[string]string{"error": failing, "slow": slow, "new shape": variant} {
		if !kept[tr] {
			t.Errorf("%s run was dropped", name)
		}
	}

	// The counting layer is untouched: every run still counts.
	flows, _ := st.Flows(ctx, "p", "yerel", clock)
	total, errs := 0, 0
	for _, f := range flows {
		total += f.Runs24h
		errs += f.Errors24h
	}
	if total != 43 || errs != 1 {
		t.Errorf("counts after sampling: runs=%d errors=%d, want 43 and 1", total, errs)
	}
	d, _ := st.Flow(ctx, "p", "yerel", flows[0].FlowID, clock)
	sampledOut := 0
	for _, r := range d.Runs {
		if r.SampledOut {
			sampledOut++
		}
	}
	if sampledOut == 0 {
		t.Error("recent runs do not show which traces were sampled out")
	}

	// A late piece of a dropped trace is dropped too, and does not rewrite the run.
	late := span(ordinary[20], "00000000000000ff", "", hour.Add(20*time.Second), model.Span{Service: "web-browser", Kind: model.KindInternal, Name: "x",
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Listele", "lanthra.screen": "/"}})
	late.IngestedAt = clock
	if err := st.Write(ctx, model.Batch{Spans: []model.Span{late}}); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(5 * time.Second)
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := countTracesWithSpans(t, st); got != 13 {
		t.Errorf("late piece of a dropped trace was kept: %d traces with spans, want 13", got)
	}
}

func TestHeadSamplingWeightsCounts(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Now().UTC()
	clock := now.Add(5 * time.Second)
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock }}
	e.Reset(now.Add(-time.Minute))
	for i := 0; i < 2; i++ {
		request(t, st, i, now.Add(time.Duration(i)*time.Millisecond), func(s *model.Span) { s.Attrs["lanthra.sample_rate"] = "0.25" }, false)
	}
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	flows, _ := st.Flows(ctx, "p", "yerel", clock)
	if len(flows) != 1 || flows[0].Runs24h != 8 || !flows[0].Estimated {
		t.Fatalf("weighted flow = %+v", flows)
	}
}

// A per-project rate samples that project even with server-wide sampling off, and a rate of 0
// leaves the project alone (docs/12 §20).
func TestProjectRate(t *testing.T) {
	for _, tc := range []struct {
		name string
		rate float64
		want int
	}{{"over its plan", 1e-9, 10}, {"within its plan", 0, 20}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := open(t)
			hour := time.Now().UTC().Truncate(time.Hour)
			if time.Since(hour) < 10*time.Minute {
				hour = hour.Add(-time.Hour)
			}
			clock := hour.Add(50 * time.Minute)
			e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock },
				Sampling: Sampling{Rate: func(project string) float64 {
					if project == "p" {
						return tc.rate
					}
					return 0
				}}}
			e.Reset(hour.Add(-time.Minute))
			for i := 0; i < 20; i++ {
				request(t, st, i, hour.Add(time.Duration(i)*time.Second), nil, false)
			}
			request(t, st, 100, hour.Add(time.Minute), func(s *model.Span) { s.HTTPStatus = 500; s.Status = model.StatusError }, false)
			if _, err := e.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			clock = clock.Add(31 * time.Second)
			if _, err := e.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			if got := countTracesWithSpans(t, st); got != tc.want+1 {
				t.Errorf("traces kept = %d, want %d ordinary + the error", got, tc.want)
			}
		})
	}
}
