package store

import (
	"context"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

func batch(traceID string, start time.Time) model.Batch {
	return model.Batch{
		Services: []model.Service{{ProjectID: "p", Env: "yerel", Service: "web", Stack: "next", LastSeen: start}},
		Spans: []model.Span{
			{ProjectID: "p", Env: "yerel", TraceID: traceID, SpanID: "0000000000000001", Service: "web",
				Name: "GET /api/urunler/[id]", Kind: model.KindServer, Start: start, DurationUS: 12000,
				Status: model.StatusError, HTTPMethod: "GET", HTTPRoute: "/api/urunler/[id]", HTTPStatus: 500,
				Attrs: map[string]string{"otel.scope": "next.js"}, IngestedAt: start},
			{ProjectID: "p", Env: "yerel", TraceID: traceID, SpanID: "0000000000000002", ParentSpanID: "0000000000000001",
				Service: "web", Name: "fetch GET", Kind: model.KindClient, Start: start.Add(time.Millisecond),
				DurationUS: 8000, DBSystem: "supabase", DBCollection: "urunler", DBOperation: "select", IngestedAt: start},
		},
		Exceptions: []model.Exception{{ExceptionID: traceID, ProjectID: "p", Env: "yerel", Service: "web",
			TS: start, TraceID: traceID, SpanID: "0000000000000001", Source: "span_event", Type: "TypeError", Message: "x"}},
	}
}

func open(t *testing.T) *SQLite {
	t.Helper()
	s, err := OpenSQLite(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestWriteReadRoundTrip(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	id := "0102030405060708090a0b0c0d0e0f10"
	if err := s.Write(ctx, batch(id, now)); err != nil {
		t.Fatal(err)
	}
	// Exporter retry: same spans again must not duplicate.
	if err := s.Write(ctx, batch(id, now)); err != nil {
		t.Fatal(err)
	}
	spans, exs, err := s.Trace(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || len(exs) != 1 {
		t.Fatalf("spans=%d exceptions=%d, want 2 and 1", len(spans), len(exs))
	}
	if !spans[0].Start.Equal(now) || spans[0].HTTPStatus != 500 || spans[1].DBCollection != "urunler" || spans[0].Attrs["otel.scope"] != "next.js" {
		t.Errorf("round trip mismatch: %+v", spans[0])
	}

	list, err := s.RecentTraces(ctx, "p", "yerel", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Route != "/api/urunler/[id]" || list[0].SpanCount != 2 || !list[0].HasError {
		t.Errorf("recent = %+v", list)
	}
	if other, _ := s.RecentTraces(ctx, "baska", "yerel", 10); len(other) != 0 {
		t.Error("project scoping leaked")
	}
}

func TestRetentionDeletes(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	old := time.Now().Add(-100 * time.Hour)
	if err := s.Write(ctx, batch("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", old)); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, batch("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", time.Now())); err != nil {
		t.Fatal(err)
	}
	n, err := s.DeleteBefore(ctx, time.Now().Add(-72*time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, err %v", n, err)
	}
	st, _ := s.Stats(ctx)
	if st.Spans != 2 || st.Exceptions != 1 {
		t.Errorf("stats after retention = %+v", st)
	}
}

func TestReopenKeepsDataAndSchema(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := OpenSQLite(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, batch("cccccccccccccccccccccccccccccccc", time.Now())); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s2, err := OpenSQLite(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	v, _ := s2.SchemaVersion(ctx)
	st, _ := s2.Stats(ctx)
	if v != len(migrations) || st.Spans != 2 {
		t.Errorf("version=%d spans=%d", v, st.Spans)
	}
}

func TestQueueBackpressureAndDrain(t *testing.T) {
	s := open(t)
	q := NewQueue(s, 2, nil)
	if !q.Offer(batch("dddddddddddddddddddddddddddddddd", time.Now())) || !q.Offer(batch("eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", time.Now())) {
		t.Fatal("queue should accept up to capacity")
	}
	if q.Offer(batch("ffffffffffffffffffffffffffffffff", time.Now())) {
		t.Fatal("full queue must refuse (backpressure)")
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.Start(ctx)
	cancel()
	q.Wait()
	st, _ := s.Stats(context.Background())
	if st.Spans != 4 {
		t.Errorf("drained spans = %d, want 4", st.Spans)
	}
}

// A project's own retention deletes only that project's raw data (docs/12 §20).
func TestProjectRetentionDeletesOnlyThatProject(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	old := time.Now().Add(-100 * time.Hour)
	if err := s.Write(ctx, batch("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", old)); err != nil {
		t.Fatal(err)
	}
	other := batch("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", old)
	for i := range other.Spans {
		other.Spans[i].ProjectID = "q"
	}
	for i := range other.Exceptions {
		other.Exceptions[i].ProjectID = "q"
	}
	if err := s.Write(ctx, other); err != nil {
		t.Fatal(err)
	}
	n, err := s.DeleteProjectBefore(ctx, "p", time.Now().Add(-72*time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, err %v", n, err)
	}
	if spans, _, _ := s.Trace(ctx, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"); len(spans) != 2 {
		t.Errorf("the other project lost data: %d spans left", len(spans))
	}
	if _, err := s.DeleteProjectBefore(ctx, "", time.Now()); err == nil {
		t.Error("an empty project deleted everything")
	}
}
