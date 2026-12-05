package engine

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/normalize"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

var update = flag.Bool("update", false, "rewrite golden files")

func span(trace, id, parent string, start time.Time, s model.Span) model.Span {
	s.ProjectID, s.Env, s.TraceID, s.SpanID, s.ParentSpanID, s.Start = "p", "yerel", trace, id, parent, start
	if s.Attrs == nil {
		s.Attrs = map[string]string{}
	}
	s.DurationUS = 1000
	s.IngestedAt = start
	return s
}

func open(t *testing.T) *store.SQLite {
	t.Helper()
	st, err := store.OpenSQLite(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// Server spans arrive first, the browser action later. The run must end up exactly once,
// under the action's flow; the provisional server-only flow keeps no runs.
func TestLateBrowserDataMovesRunWithoutDuplicates(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Now().UTC()
	clock := now
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock }}
	e.Reset(now.Add(-time.Hour))

	const tr = "0123456789abcdef0123456789abcdef"
	serverSpans := model.Batch{Spans: []model.Span{
		span(tr, "0000000000000003", "0000000000000002", now, model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "POST", HTTPRoute: "/api/sepet", HTTPStatus: 201}),
		span(tr, "0000000000000004", "0000000000000003", now, model.Span{Service: "web", Kind: model.KindClient, DBSystem: "supabase", DBCollection: "sepet_kalemleri", DBOperation: "insert"}),
	}}
	if err := st.Write(ctx, serverSpans); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(5 * time.Second)
	if n, err := e.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("tick 1: n=%d err=%v", n, err)
	}
	list, _ := st.Flows(ctx, "p", "yerel", clock)
	if len(list) != 1 || list[0].TriggerKind != "istek" {
		t.Fatalf("after server spans: %+v", list)
	}

	late := now.Add(6 * time.Second)
	browser := model.Batch{Spans: []model.Span{
		span(tr, "0000000000000001", "", now.Add(-10*time.Millisecond), model.Span{Service: "web-browser", Kind: model.KindInternal, Name: "Sepete ekle",
			Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Sepete ekle", "lanthra.screen": "/urun/[id]"}}),
		span(tr, "0000000000000002", "0000000000000001", now.Add(-5*time.Millisecond), model.Span{Service: "web-browser", Kind: model.KindClient, HTTPMethod: "POST", URLPath: "/api/sepet",
			Attrs: map[string]string{"lanthra.step": "fetch"}}),
	}}
	for i := range browser.Spans {
		browser.Spans[i].IngestedAt = late
	}
	if err := st.Write(ctx, browser); err != nil {
		t.Fatal(err)
	}
	clock = late.Add(5 * time.Second)
	if n, err := e.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("tick 2: n=%d err=%v", n, err)
	}
	list, _ = st.Flows(ctx, "p", "yerel", clock)
	var action, server *store.FlowSummary
	for i := range list {
		switch list[i].TriggerKind {
		case "eylem":
			action = &list[i]
		case "istek":
			server = &list[i]
		}
	}
	if action == nil || action.Runs24h != 1 || action.Name != "Sepete ekle · /urun/[id] ekranı" || len(action.Steps) != 3 {
		t.Fatalf("action flow = %+v", action)
	}
	if server != nil && server.Runs24h != 0 {
		t.Errorf("provisional flow kept a run: %+v", server)
	}
	// Processing again is idempotent.
	e.Reset(now.Add(-time.Hour))
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	d, _ := st.Flow(ctx, "p", "yerel", action.FlowID, clock)
	if d.Runs24h != 1 || len(d.Runs) != 1 || len(d.Shapes) != 1 || !d.Shapes[0].Primary {
		t.Errorf("after reprocess: runs=%d shapes=%+v", d.Runs24h, d.Shapes)
	}
}

// Golden (F3.15): the real Next.js trace batch recorded in F1.22 → flow list.
func TestGoldenFlowsFromRecordedTrace(t *testing.T) {
	const in = "../../normalize/testdata/next-16.4.6_vercel-otel-2.3.0/traces-0001.pb"
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Skip(err)
	}
	req := &coltrace.ExportTraceServiceRequest{}
	if err := proto.Unmarshal(raw, req); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st := open(t)
	b := normalize.Traces(req, normalize.Options{DefaultProject: "p", DefaultEnv: "yerel", Now: func() time.Time { return time.Unix(0, 0) }})
	if err := st.Write(ctx, b); err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st, Now: func() time.Time { return time.Now().Add(time.Hour) }}
	e.Reset(time.Unix(-1, 0))
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	// Flows are listed relative to the recording's own time so 24 h counters are stable.
	list, err := st.Flows(ctx, "kucuk-dukkan", "yerel", latest(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		list, _ = st.Flows(ctx, "p", "yerel", latest(b))
	}
	var lines []string
	for _, f := range list {
		var steps []string
		for _, s := range f.Steps {
			x := s.Kind + ":" + s.Technical
			if s.Repeat > 1 {
				x += fmt.Sprintf(" ×%d", s.Repeat)
			}
			steps = append(steps, x)
		}
		lines = append(lines, fmt.Sprintf("%s | %s | runs=%d errors=%d | %s", f.TriggerKind, f.Name, f.Runs24h, f.Errors24h, strings.Join(steps, " → ")))
	}
	sort.Strings(lines)
	got, _ := json.MarshalIndent(lines, "", "  ")
	got = append(got, '\n')
	const golden = "testdata/next-16.4.6_flows.golden.json"
	if *update {
		_ = os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("missing golden; run with -update: %v", err)
	}
	if string(want) != string(got) {
		t.Errorf("flows differ from %s; run with -update if intended\n%s", golden, got)
	}
}

func latest(b model.Batch) time.Time {
	var t time.Time
	for _, s := range b.Spans {
		if s.Start.After(t) {
			t = s.Start
		}
	}
	return t.Add(time.Minute)
}

// F9: error → issue → agent reports a fix → 3 clean runs of the same flow → verified.
// And the other way: the error comes back after the fix → back to Gönderildi.
func TestVerificationLoop(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	clock := time.Now().UTC()
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock }}
	e.Reset(clock.Add(-time.Hour))

	n := 0
	run := func(fail bool) {
		n++
		tr := fmt.Sprintf("%032x", n)
		at := clock
		srv := model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/urunler/[id]", HTTPStatus: 200}
		b := model.Batch{}
		if fail {
			srv.HTTPStatus, srv.Status = 500, model.StatusError
			b.Exceptions = []model.Exception{{ExceptionID: tr, ProjectID: "p", Env: "yerel", Service: "web", TS: at, TraceID: tr,
				SpanID: "0000000000000001", Source: "span_event", Type: "TypeError", Message: "Cannot read properties of null (reading 'trim')"}}
		}
		b.Spans = []model.Span{
			span(tr, "0000000000000001", "", at, srv),
			span(tr, "0000000000000002", "0000000000000001", at, model.Span{Service: "web", Kind: model.KindClient, DBSystem: "supabase", DBCollection: "urunler", DBOperation: "select"}),
		}
		if err := st.Write(ctx, b); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(5 * time.Second)
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	state := func() string {
		d, err := st.Issue(ctx, "p", "yerel", 1, clock, 0)
		if err != nil {
			t.Fatal(err)
		}
		return d.State
	}

	run(true)
	if s := state(); s != store.StateNew {
		t.Fatalf("after first failure: %s", s)
	}
	if err := st.MarkFixAttempted(ctx, "p", "yerel", 1, "null kontrolü eklendi", nil, ""); err != nil {
		t.Fatal(err)
	}
	ev, _ := st.IssueEvidence(ctx, "p", "yerel", 1)
	if ev.Verdict != "not_triggered" {
		t.Errorf("before any run: %+v", ev)
	}
	run(false)
	run(false)
	if ev, _ := st.IssueEvidence(ctx, "p", "yerel", 1); ev.Verdict != "pending" || ev.CleanRuns != 2 || state() != store.StateAwaiting {
		t.Errorf("after 2 clean runs: %+v state=%s", ev, state())
	}
	run(false)
	if s := state(); s != store.StateVerified {
		t.Fatalf("after 3 clean runs: %s", s)
	}
	// verify_fix after verification still reports the evidence that verified it.
	if ev, _ := st.IssueEvidence(ctx, "p", "yerel", 1); ev.Verdict != "verified" || ev.CleanRuns != 3 {
		t.Errorf("evidence after verification: %+v", ev)
	}

	// Regression after verification.
	run(true)
	if s := state(); s != store.StateRegress {
		t.Fatalf("after failure past verification: %s", s)
	}
	// A second attempt that does not hold sends it back.
	if err := st.RecordDispatch(ctx, "p", "yerel", 1, "baglanti", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkFixAttempted(ctx, "p", "yerel", 1, "ikinci deneme", nil, ""); err != nil {
		t.Fatal(err)
	}
	run(true)
	if s := state(); s != store.StateSent {
		t.Fatalf("failed fix attempt: %s, want %s", s, store.StateSent)
	}
}

// F15.6: on a live server a fix counts only once it is deployed. Runs of the release that was
// live at the fix neither verify nor fail it; three clean runs of a newer release verify it
// "on live" (docs/12 §11, §13.6).
func TestLiveVerificationWaitsForDeploy(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	st.Live = true
	clock := time.Now().UTC()
	e := &Engine{Store: st, Quiet: time.Second, Now: func() time.Time { return clock }}
	e.Reset(clock.Add(-time.Hour))
	n := 0
	run := func(fail bool, release string) {
		n++
		tr := fmt.Sprintf("%032x", n)
		srv := model.Span{Service: "web", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/urunler/[id]", HTTPStatus: 200, ReleaseID: release}
		b := model.Batch{}
		if fail {
			srv.HTTPStatus, srv.Status = 500, model.StatusError
			b.Exceptions = []model.Exception{{ExceptionID: tr, ProjectID: "p", Env: "yerel", Service: "web", TS: clock, TraceID: tr,
				SpanID: "0000000000000001", Source: "span_event", Type: "TypeError", Message: "Cannot read properties of null (reading 'trim')"}}
		}
		b.Spans = []model.Span{span(tr, "0000000000000001", "", clock, srv)}
		if err := st.Write(ctx, b); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(5 * time.Second)
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	state := func() string {
		d, err := st.Issue(ctx, "p", "yerel", 1, clock, 0)
		if err != nil {
			t.Fatal(err)
		}
		return d.State
	}

	run(true, "v1")
	if err := st.MarkFixAttempted(ctx, "p", "yerel", 1, "null kontrolü", nil, ""); err != nil {
		t.Fatal(err)
	}
	// Before the deploy: v1 still runs, cleanly and not.
	for range 4 {
		run(false, "v1")
	}
	run(true, "v1")
	ev, _ := st.IssueEvidence(ctx, "p", "yerel", 1)
	if ev.Verdict != "not_deployed" || ev.FixedIn != "v1" || state() != store.StateAwaiting {
		t.Fatalf("before deploy: %+v state=%s", ev, state())
	}
	// v2 is deployed: two clean runs are not yet enough, the third verifies.
	run(false, "v2")
	run(false, "v2")
	if ev, _ := st.IssueEvidence(ctx, "p", "yerel", 1); ev.Verdict != "pending" || ev.Deployed != "v2" || ev.CleanRuns != 2 {
		t.Fatalf("after deploy, 2 runs: %+v", ev)
	}
	run(false, "v2")
	if s := state(); s != store.StateVerified {
		t.Fatalf("after 3 clean v2 runs: %s", s)
	}
	d, _ := st.Issue(ctx, "p", "yerel", 1, clock, 5)
	if last := d.History[len(d.History)-1]; !strings.HasPrefix(last.Reason, "canlıda doğrulandı: v2") {
		t.Errorf("reason: %q", last.Reason)
	}
}
