package issues

import (
	"fmt"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

var t0 = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

type tb struct {
	trace string
	spans []model.Span
	n     int
}

func (b *tb) add(parent string, s model.Span) string {
	b.n++
	s.TraceID, s.SpanID, s.ParentSpanID = b.trace, fmt.Sprintf("%016x", b.n), parent
	s.ProjectID, s.Env = "kd", "yerel"
	s.Start = t0.Add(time.Duration(b.n) * time.Millisecond)
	if s.Attrs == nil {
		s.Attrs = map[string]string{}
	}
	b.spans = append(b.spans, s)
	return s.SpanID
}

var noRoots RootsFunc = func(string) symbolicate.Roots { return symbolicate.Roots{} }

func derive(t *testing.T, spans []model.Span, exs []model.Exception) *Occurrence {
	t.Helper()
	run, ok := flows.Extract(spans, exs)
	if !ok {
		t.Fatal("no run")
	}
	return Derive(run, spans, exs, noRoots, &symbolicate.Resolver{}, Options{Dev: true})
}

const stackH1 = "TypeError: Cannot read properties of null (reading 'trim')\n" +
	"    at GET (C:\\app\\app\\api\\urunler\\[id]\\route.ts:17:53)\n" +
	"    at process.processTicksAndRejections (node:internal/process/task_queues:105:5)"

// H1 on product page: action → fetch → server (500) → inner span with the exception.
func h1(trace string, productID int) ([]model.Span, []model.Exception) {
	b := &tb{trace: trace}
	a := b.add("", model.Span{Service: "kd-browser", Kind: model.KindInternal,
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Sepete ekle", "lanthra.screen": "/urun/[id]"}})
	f := b.add(a, model.Span{Service: "kd-browser", Kind: model.KindClient, HTTPMethod: "GET",
		URLPath: fmt.Sprintf("/api/urunler/%d", productID), HTTPStatus: 500, Status: model.StatusError, Attrs: map[string]string{"lanthra.step": "fetch"}})
	s := b.add(f, model.Span{Service: "kd-next", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/urunler/[id]", HTTPStatus: 500, Status: model.StatusError})
	in := b.add(s, model.Span{Service: "kd-next", Kind: model.KindInternal, Name: "executing api route"})
	exs := []model.Exception{
		{ExceptionID: trace + "s", SpanID: in, TraceID: trace, Service: "kd-next", Source: "span_event", Type: "TypeError",
			Message: "Cannot read properties of null (reading 'trim')", StacktraceRaw: stackH1, TS: t0},
		// Chained: the page also logged a browser error for the failed request.
		{ExceptionID: trace + "b", SpanID: a, TraceID: trace, Source: "browser", Type: "Error", Message: fmt.Sprintf("İstek başarısız (500) ürün %d", productID), TS: t0},
	}
	return b.spans, exs
}

func TestSameErrorDifferentIDsOneIssue(t *testing.T) {
	sa, ea := h1("aa", 1)
	sb, eb := h1("bb", 57)
	a := derive(t, sa, ea)
	b := derive(t, sb, eb)
	if a == nil || b == nil {
		t.Fatal("no occurrence")
	}
	if a.IssueID != b.IssueID {
		t.Error("same error with different product ids split into two issues")
	}
	// Chained browser + server errors: one occurrence, rooted at the server exception.
	if a.Kind != KindError || a.ErrorType != "TypeError" || a.StepTechnical != "GET /api/urunler/[id]" || a.StepKind != flows.KindRequest {
		t.Errorf("occurrence = %+v", a)
	}
	if a.Title != "TypeError: Cannot read properties of null (reading 'trim')" {
		t.Errorf("title = %q", a.Title)
	}
	if a.TopFrame == nil || a.TopFrame.File != "C:/app/app/api/urunler/[id]/route.ts" || a.TopFrame.Line != 17 {
		t.Errorf("top frame = %+v", a.TopFrame)
	}
}

// Line numbers move with every edit; they must not split the issue.
func TestLineChangeKeepsIssue(t *testing.T) {
	s1, e1 := h1("aa", 1)
	s2, e2 := h1("bb", 1)
	e2[0].StacktraceRaw = "TypeError: x\n    at GET (C:\\app\\app\\api\\urunler\\[id]\\route.ts:42:9)"
	if derive(t, s1, e1).IssueID != derive(t, s2, e2).IssueID {
		t.Error("line change created a new issue")
	}
}

func TestHTTPFailureWithoutException(t *testing.T) {
	b := &tb{trace: "cc"}
	a := b.add("", model.Span{Service: "kd-browser", Kind: model.KindInternal,
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Kaldır", "lanthra.screen": "/sepet"}})
	// H9: the page calls a route that does not exist; no server span answers.
	b.add(a, model.Span{Service: "kd-browser", Kind: model.KindClient, HTTPMethod: "DELETE", URLPath: "/api/sepet-kalemi/3", HTTPStatus: 404,
		Attrs: map[string]string{"lanthra.step": "fetch"}})
	o := derive(t, b.spans, nil)
	if o == nil || o.Kind != KindHTTP || o.Title != "DELETE /api/sepet-kalemi/[id] → 404" || o.FailedSeq != 1 {
		t.Fatalf("occurrence = %+v", o)
	}
}

func TestSuccessfulRunHasNoOccurrence(t *testing.T) {
	b := &tb{trace: "dd"}
	b.add("", model.Span{Service: "kd-next", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/urunler", HTTPStatus: 200})
	if o := derive(t, b.spans, nil); o != nil {
		t.Fatalf("unexpected occurrence %+v", o)
	}
	// 409 is "bilgi", not an issue by default.
	b2 := &tb{trace: "ee"}
	b2.add("", model.Span{Service: "kd-next", Kind: model.KindServer, HTTPMethod: "POST", HTTPRoute: "/api/siparis", HTTPStatus: 409})
	if o := derive(t, b2.spans, nil); o != nil {
		t.Fatalf("409 opened an issue: %+v", o)
	}
}

func TestBrowserErrorOnScreen(t *testing.T) {
	b := &tb{trace: "ff"}
	b.add("", model.Span{Service: "kd-browser", Kind: model.KindInternal,
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Sepete ekle", "lanthra.screen": "/urun/[id]"}})
	exs := []model.Exception{{Source: "browser", Type: "TypeError", Message: "Cannot read properties of undefined (reading 'adet')",
		StacktraceRaw: "TypeError: x\n    at sepeteEkle (http://localhost:3000/_next/static/chunks/a.js:49:25)"}}
	o := derive(t, b.spans, exs)
	if o == nil || o.Kind != KindBrowser || o.StepKind != flows.KindScreen || o.Screen != "/urun/[id]" {
		t.Fatalf("occurrence = %+v", o)
	}
}

func TestNoiseIsIgnored(t *testing.T) {
	b := &tb{trace: "gg"}
	b.add("", model.Span{Service: "kd-browser", Kind: model.KindInternal,
		Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "x", "lanthra.screen": "/"}})
	for _, e := range []model.Exception{
		{Source: "browser", Type: "ChunkLoadError", Message: "Loading chunk 3 failed"},
		{Source: "browser", Type: "AbortError", Message: "The user aborted a request."},
		{Source: "browser", Type: "Error", Message: "ResizeObserver loop completed with undelivered notifications."},
		{Source: "browser", Type: "TypeError", Message: "x", StacktraceRaw: "TypeError: x\n    at f (chrome-extension://abc/content.js:1:2)"},
	} {
		if o := derive(t, b.spans, []model.Exception{e}); o != nil {
			t.Errorf("%s/%s should be noise, got %+v", e.Type, e.Message, o)
		}
	}
}

func TestMessageTemplate(t *testing.T) {
	for in, want := range map[string]string{
		"Cannot read properties of null (reading 'trim')":                                 "Cannot read properties of null (reading 'trim')",
		"Sipariş 42 bulunamadı":                                                           "Sipariş <sayı> bulunamadı",
		"duplicate key value violates unique constraint \"siparisler_tekil_anahtar_key\"": "duplicate key value violates unique constraint \"siparisler_tekil_anahtar_key\"",
		"user [e-posta] not found":                                                        "user <adres> not found",
		"id 550e8400-e29b-41d4-a716-446655440000 missing":                                 "id <kimlik> missing",
		"Ödeme servisi 500 döndü":                                                         "Ödeme servisi <sayı> döndü",
		"value 'a long quoted value with spaces' rejected":                                "value <değer> rejected",
	} {
		if got := MessageTemplate(in); got != want {
			t.Errorf("MessageTemplate(%q) = %q, want %q", in, got, want)
		}
	}
}

// docs/07 §2.2: a 401, 403 or 404 counts when the app's own screen made the call, not when someone
// (a script, a probe, the address bar) called the API directly (a real ASP.NET Core app: 26 issues from one probe).
func TestDirect401And403And404AreNotIssues(t *testing.T) {
	for _, status := range []int{401, 403, 404} {
		b := &tb{trace: fmt.Sprintf("d%d", status)}
		b.add("", model.Span{Service: "demo", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/Users/{id}", HTTPStatus: status})
		if o := derive(t, b.spans, nil); o != nil {
			t.Errorf("direct %d opened an issue: %+v", status, o)
		}

		s := &tb{trace: fmt.Sprintf("s%d", status)}
		a := s.add("", model.Span{Service: "kd-browser", Kind: model.KindInternal,
			Attrs: map[string]string{"lanthra.step": "action", "lanthra.action.label": "Aç", "lanthra.screen": "/kullanicilar"}})
		f := s.add(a, model.Span{Service: "kd-browser", Kind: model.KindClient, HTTPMethod: "GET", URLPath: "/api/Users/7",
			HTTPStatus: status, Attrs: map[string]string{"lanthra.step": "fetch"}})
		s.add(f, model.Span{Service: "demo", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/Users/{id}", HTTPStatus: status})
		if o := derive(t, s.spans, nil); o == nil || o.HTTPStatus != status {
			t.Errorf("%d from a screen did not open an issue: %+v", status, o)
		}
	}
}

// Real shape from an ASP.NET Core app with the database stopped: the innermost frame is the socket, not Npgsql.
const stackEFTransient = "System.InvalidOperationException: An exception has been raised that is likely due to a transient failure.\n" +
	" ---> Npgsql.NpgsqlException (0x80004005): Exception while reading from stream\n" +
	" ---> System.Net.Sockets.SocketException (10053): An established connection was aborted.\n" +
	"   at System.Net.Sockets.Socket.AwaitableSocketAsyncEventArgs.CreateException(SocketError error, Boolean forAsyncThrow)\n" +
	"   at Microsoft.EntityFrameworkCore.Storage.ExecutionStrategy.ExecuteImplementationAsync[TState,TResult](Func`4 operation, TState state, CancellationToken cancellationToken)\n" +
	"   at Demo.Application.Branches.GetBranchesHandler.Handle(GetBranchesQuery request, CancellationToken ct) in /src/backend/src/Demo.Application/Branches/GetBranches.cs:line 31"

const stackNotFound = "Demo.Domain.NotFoundException: Branch was not found.\n" +
	"   at Demo.Application.Branches.GetBranchHandler.Handle(GetBranchQuery request, CancellationToken ct) in /src/backend/src/Demo.Application/Branches/GetBranch.cs:line 22"

// An exception whose request ended in 4xx was handled by the app; the 4xx table judges it.
// Except when it came from the data layer: a database that is down is never the caller's fault
// (a real app answered 400 with EF Core's transient-failure message).
func TestHandled4xxExceptionCountsOnlyFromDataLayer(t *testing.T) {
	run := func(trace string, status int, typ, stack string) *Occurrence {
		b := &tb{trace: trace}
		s := b.add("", model.Span{Service: "demo", Kind: model.KindServer, HTTPMethod: "GET", HTTPRoute: "/api/Branches", HTTPStatus: status})
		exs := []model.Exception{{ExceptionID: trace, SpanID: s, TraceID: trace, Service: "demo", Source: "span_event",
			Type: typ, Message: "x", StacktraceRaw: stack, TS: t0}}
		return derive(t, b.spans, exs)
	}
	if o := run("db", 400, "System.InvalidOperationException", stackEFTransient); o == nil || o.Kind != KindError {
		t.Errorf("data-layer exception behind a 400 was not an error: %+v", o)
	}
	if o := run("nf", 400, "Demo.Domain.NotFoundException", stackNotFound); o != nil {
		t.Errorf("an app exception answered with 400 opened an issue: %+v", o)
	}
	if o := run("np", 409, "Npgsql.PostgresException", "Npgsql.PostgresException: 23505: duplicate key"); o == nil || o.Kind != KindError {
		t.Errorf("a data-library exception type behind a 409 was not an error: %+v", o)
	}
	if o := run("ok5", 500, "Demo.Domain.NotFoundException", stackNotFound); o == nil || o.Kind != KindError {
		t.Errorf("an exception behind a 500 stopped being an error: %+v", o)
	}
}
