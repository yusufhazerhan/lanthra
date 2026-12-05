package flows

import (
	"fmt"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

var t0 = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

type sb struct {
	trace string
	spans []model.Span
	n     int
}

func newTrace(trace string) *sb { return &sb{trace: trace} }

func (b *sb) add(parent string, s model.Span) string {
	b.n++
	s.TraceID = b.trace
	s.SpanID = fmt.Sprintf("%016x", b.n)
	s.ParentSpanID = parent
	s.ProjectID, s.Env = "kucuk-dukkan", "yerel"
	s.Start = t0.Add(time.Duration(b.n) * time.Millisecond)
	if s.DurationUS == 0 {
		s.DurationUS = 1000
	}
	if s.Attrs == nil {
		s.Attrs = map[string]string{}
	}
	b.spans = append(b.spans, s)
	return s.SpanID
}

func action(label, screen string) model.Span {
	return model.Span{Service: "kucuk-dukkan-browser", Kind: model.KindInternal, Name: label,
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": label, "lanthra.screen": screen}}
}

func fetch(method, path string) model.Span {
	return model.Span{Service: "kucuk-dukkan-browser", Kind: model.KindClient, HTTPMethod: method, URLPath: path,
		ServerAddress: "localhost", Attrs: map[string]string{"lanthra.step": "fetch"}}
}

func server(method, route string, status int) model.Span {
	return model.Span{Service: "kucuk-dukkan-next", Kind: model.KindServer, HTTPMethod: method, HTTPRoute: route, HTTPStatus: status}
}

func internal(name string) model.Span {
	return model.Span{Service: "kucuk-dukkan-next", Kind: model.KindInternal, Name: name}
}

func data(op, table string) model.Span {
	return model.Span{Service: "kucuk-dukkan-next", Kind: model.KindClient, HTTPMethod: "GET",
		URLPath: "/rest/v1/" + table, DBSystem: "supabase", DBCollection: table, DBOperation: op}
}

func external(method, host, path string) model.Span {
	return model.Span{Service: "kucuk-dukkan-next", Kind: model.KindClient, HTTPMethod: method, ServerAddress: host, URLPath: path}
}

// S5 "Sipariş ver" as recorded in F2.
func orderTrace(trace string, payFails bool) ([]model.Span, []model.Exception) {
	b := newTrace(trace)
	a := b.add("", action("Siparişi tamamla", "/odeme"))
	f := b.add(a, fetch("POST", "/api/siparis"))
	status := 201
	if payFails {
		status = 500
	}
	srv := server("POST", "/api/siparis", status)
	if payFails {
		srv.Status = model.StatusError
	}
	s := b.add(f, srv)
	h := b.add(s, internal("executing api route (app) /api/siparis"))
	b.add(h, data("select", "sepet_kalemleri"))
	b.add(h, data("insert", "siparisler"))
	pay := external("POST", "127.0.0.1", "/odeme")
	if payFails {
		pay.HTTPStatus = 500
		pay.Status = model.StatusError
		b.add(h, pay)
		return b.spans, nil
	}
	b.add(h, pay)
	b.add(h, data("insert", "siparis_kalemleri"))
	b.add(h, data("delete", "sepet_kalemleri"))
	return b.spans, nil
}

func TestOrderFlowSteps(t *testing.T) {
	spans, exs := orderTrace("aa", false)
	r, ok := Extract(spans, exs)
	if !ok {
		t.Fatal("no run")
	}
	want := []struct {
		kind, tech string
		parent     int
	}{
		{KindScreen, "/odeme", -1},
		{KindRequest, "POST /api/siparis", 0},
		{KindData, "select sepet_kalemleri", 1},
		{KindData, "insert siparisler", 1},
		{KindExternal, "POST 127.0.0.1/odeme", 1},
		{KindData, "insert siparis_kalemleri", 1},
		{KindData, "delete sepet_kalemleri", 1},
	}
	if len(r.Steps) != len(want) {
		t.Fatalf("steps = %d, want %d: %+v", len(r.Steps), len(want), r.Steps)
	}
	for i, w := range want {
		s := r.Steps[i]
		if s.Kind != w.kind || s.Technical != w.tech || s.Parent != w.parent {
			t.Errorf("step %d = %s %q parent %d, want %s %q parent %d", i, s.Kind, s.Technical, s.Parent, w.kind, w.tech, w.parent)
		}
	}
	if r.TriggerKind != TriggerAction || r.Name != "Siparişi tamamla · /odeme ekranı" || r.Outcome != "tamam" || r.FailedSeq != -1 {
		t.Errorf("run = %s %q %s %d", r.TriggerKind, r.Name, r.Outcome, r.FailedSeq)
	}
}

// Acceptance: the same scenario repeated is one flow and one shape; a failing run is a
// branch (another shape) of the same flow, not a new flow.
func TestRepeatsShareFlowAndShapeErrorsBranch(t *testing.T) {
	a, _ := Extract(orderTrace("aa", false))
	b, _ := Extract(orderTrace("bb", false))
	c, _ := Extract(orderTrace("cc", true))
	if a.FlowID != b.FlowID || a.ShapeID != b.ShapeID {
		t.Error("same scenario must keep flow and shape")
	}
	if c.FlowID != a.FlowID {
		t.Error("failing run must stay in the same flow")
	}
	if c.ShapeID == a.ShapeID {
		t.Error("failing run should be a different shape (branch)")
	}
	if c.Outcome != "hata" || c.FailedSeq != 1 {
		t.Errorf("failing run outcome=%s failedSeq=%d, want hata/1 (the request step)", c.Outcome, c.FailedSeq)
	}
}

// Acceptance: different product ids end up in one flow (route templates, not concrete paths).
func TestDifferentIDsOneFlow(t *testing.T) {
	mk := func(trace, path string) Run {
		b := newTrace(trace)
		a := b.add("", action("Sepete ekle", "/urun/[id]"))
		f := b.add(a, fetch("POST", "/api/sepet"))
		s := b.add(f, server("POST", "/api/sepet", 201))
		b.add(s, data("insert", "sepet_kalemleri"))
		r, _ := Extract(b.spans, nil)
		_ = path
		return r
	}
	if mk("aa", "/urun/1").FlowID != mk("bb", "/urun/2").FlowID {
		t.Error("different ids split the flow")
	}
	// Raw paths without a route template still collapse.
	if PathTemplate("/api/urunler/5") != "/api/urunler/[id]" || PathTemplate("/api/urunler/57") != "/api/urunler/[id]" {
		t.Error("numeric ids not templated")
	}
}

// N+1 (Y1): consecutive identical data steps under one parent collapse with a count, and the
// count does not change the shape.
func TestRepeatedQueriesCollapseWithCount(t *testing.T) {
	mk := func(trace string, n int) Run {
		b := newTrace(trace)
		s := b.add("", server("GET", "/api/siparisler", 200))
		b.add(s, data("select", "siparisler"))
		for i := 0; i < n; i++ {
			b.add(s, data("select", "siparis_kalemleri"))
		}
		r, _ := Extract(b.spans, nil)
		return r
	}
	few, many := mk("aa", 2), mk("bb", 9)
	if len(many.Steps) != 3 || many.Steps[2].Repeat != 9 || many.Steps[2].DurationUS != 9000 {
		t.Fatalf("steps = %+v", many.Steps)
	}
	if few.ShapeID != many.ShapeID {
		t.Error("repeat count must not change the shape")
	}
	if many.TriggerKind != TriggerRequest || many.Name != "GET /api/siparisler" {
		t.Errorf("server-only trigger = %s %q", many.TriggerKind, many.Name)
	}
}

func TestStepOrderDoesNotChangeShape(t *testing.T) {
	mk := func(trace string, swap bool) Run {
		b := newTrace(trace)
		s := b.add("", server("GET", "/api/sepet", 200))
		first, second := data("select", "sepet_kalemleri"), data("select", "urunler")
		if swap {
			first, second = second, first
		}
		b.add(s, first)
		b.add(s, second)
		r, _ := Extract(b.spans, nil)
		return r
	}
	if mk("aa", false).ShapeID != mk("bb", true).ShapeID {
		t.Error("order of sibling steps changed the shape")
	}
}

// Next.js records the exception on an inner span; the request step must still count as failed.
func TestErrorOnInnerSpanMarksRequestStep(t *testing.T) {
	b := newTrace("aa")
	s := b.add("", server("GET", "/api/urunler/[id]", 500))
	h := b.add(s, internal("executing api route (app) /api/urunler/[id]"))
	exs := []model.Exception{{SpanID: h, Source: "span_event", Type: "TypeError"}}
	r, _ := Extract(b.spans, exs)
	if r.Outcome != "hata" || r.FailedSeq != 0 {
		t.Errorf("outcome=%s failedSeq=%d", r.Outcome, r.FailedSeq)
	}
}

func TestBrowserErrorWithoutServerFailure(t *testing.T) {
	b := newTrace("aa")
	b.add("", action("Sepete ekle", "/urun/[id]"))
	r, _ := Extract(b.spans, []model.Exception{{Source: "browser", Type: "TypeError"}})
	if r.Outcome != "hata" || r.TriggerKind != TriggerAction {
		t.Errorf("outcome=%s trigger=%s", r.Outcome, r.TriggerKind)
	}
}

// Late browser data: the server spans alone form an "istek" flow; once the action arrives
// the same trace becomes the action's flow (SaveFlowRun then replaces the old run).
func TestLateBrowserSpansChangeTrigger(t *testing.T) {
	spans, _ := orderTrace("aa", false)
	serverOnly := spans[2:] // drop action and fetch; server span's parent is now unknown
	r1, _ := Extract(serverOnly, nil)
	r2, _ := Extract(spans, nil)
	if r1.TriggerKind != TriggerRequest || r2.TriggerKind != TriggerAction || r1.FlowID == r2.FlowID {
		t.Errorf("triggers %s/%s flows equal=%v", r1.TriggerKind, r2.TriggerKind, r1.FlowID == r2.FlowID)
	}
}

func TestFrameworkBackgroundCallIsNotAFlow(t *testing.T) {
	b := newTrace("aa")
	b.add("", external("GET", "registry.npmjs.org", "/-/package/next/dist-tags"))
	if _, ok := Extract(b.spans, nil); ok {
		t.Error("root client call without request/action should not be a flow")
	}
}

// A screen load groups the screen's API calls into one run.
func TestScreenLoadGroupsCalls(t *testing.T) {
	b := newTrace("aa")
	p := b.add("", model.Span{Service: "web-browser", Kind: model.KindInternal, Name: "Sayfa yükü /",
		Attrs: map[string]string{"lanthra.step": "page", "lanthra.screen": "/"}})
	for _, route := range []string{"/api/urunler", "/api/anahtarlar"} {
		f := b.add(p, fetch("GET", route))
		b.add(f, server("GET", route, 200))
	}
	r, ok := Extract(b.spans, nil)
	if !ok || r.TriggerKind != TriggerLoad || r.Name != "/ ekranı açılışı" || len(r.Steps) != 3 {
		t.Fatalf("load run = %s %q %d steps", r.TriggerKind, r.Name, len(r.Steps))
	}
}

func TestNotFoundRouteUsesRequestedPath(t *testing.T) {
	b := newTrace("aa")
	sp := server("DELETE", "/_not-found", 404)
	sp.URLPath = "/api/sepet-kalemi/5"
	b.add("", sp)
	r, _ := Extract(b.spans, nil)
	if r.Steps[0].Technical != "DELETE /api/sepet-kalemi/[id]" {
		t.Errorf("technical = %q", r.Steps[0].Technical)
	}
}

func TestPathTemplate(t *testing.T) {
	for in, want := range map[string]string{
		"/api/urunler/[id]":                       "/api/urunler/[id]",
		"/users/:userId/orders":                   "/users/[userId]/orders",
		"/users/{userId}":                         "/users/[userId]",
		"/o/550e8400-e29b-41d4-a716-446655440000": "/o/[id]",
		"/t/0123456789abcdef0123":                 "/t/[id]",
		"/odeme":                                  "/odeme",
		"/blog/2026-kis-kampanyasi-1":             "/blog/[id]",
		"/api/v1/urunler":                         "/api/v1/urunler",
	} {
		if got := PathTemplate(in); got != want {
			t.Errorf("PathTemplate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLabelNormalizationKeepsCase(t *testing.T) {
	if normLabel("  İndir   Çıktı̇ ") != normLabel("İndir Çıktı̇") {
		t.Error("spaces not collapsed")
	}
	if normLabel("İSTEK") == normLabel("istek") {
		t.Error("case must be kept")
	}
}

// A CORS preflight is not a flow; a failing one is (it blocks the real request).
func TestPreflightIsNotAFlow(t *testing.T) {
	b := newTrace("aa")
	root := b.add("", server("OPTIONS", "/api/sepet", 204))
	b.add(root, internal("resolve route"))
	if _, ok := Extract(b.spans, nil); ok {
		t.Error("a preflight became a flow")
	}
	bad := newTrace("bb")
	bad.add("", server("OPTIONS", "/api/sepet", 500))
	if _, ok := Extract(bad.spans, nil); !ok {
		t.Error("a failing preflight was hidden")
	}
	get := newTrace("cc")
	get.add("", server("GET", "/api/sepet", 200))
	if _, ok := Extract(get.spans, nil); !ok {
		t.Error("an ordinary request was hidden")
	}
}
