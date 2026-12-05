// Limits and the composed quota: a project's own window and the order quotas are asked in
// (docs/12 §20).
package lanthra

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/ingest"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

type fixedLimits map[string]time.Duration

func (l fixedLimits) Retention(project string) time.Duration { return l[project] }
func (fixedLimits) SampleRate(string) float64                { return 0 }

func TestProjectRetentionKeepsTheShorterWindow(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := time.Now().Add(-10 * 24 * time.Hour)
	for i, p := range []string{"hobby", "pro", "server"} {
		sp := model.Span{ProjectID: p, Env: "canli", Service: "web", TraceID: string(rune('a'+i)) + "0000000000000000000000000000000",
			SpanID: "00000000000000a1", Name: "GET /", Kind: model.KindServer, Start: old, DurationUS: 1000, IngestedAt: old}
		sv := model.Service{ProjectID: p, Env: "canli", Service: "web", LastSeen: old}
		if err := st.Write(ctx, model.Batch{Spans: []model.Span{sp}, Services: []model.Service{sv}}); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// hobby keeps 7 days, pro 30 (longer than the server's 14: the server's window is the ceiling).
	projectRetention(ctx, st, 14*24*time.Hour, fixedLimits{"hobby": 7 * 24 * time.Hour, "pro": 30 * 24 * time.Hour}, log)
	for p, want := range map[string]int{"hobby": 0, "pro": 1, "server": 1} {
		list, err := st.RecentTraces(ctx, p, "canli", 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != want {
			t.Errorf("%s: %d traces left, want %d", p, len(list), want)
		}
	}
}

type countQuota struct{ seen int }

func (q *countQuota) Allow(_ string, n int) bool { q.seen += n; return true }

// The extension sees only what the built-in bucket let through, so it can count accepted spans.
func TestQuotaAskedAfterTheBucket(t *testing.T) {
	extra := &countQuota{}
	q := bothQuota{builtin: &ingest.Quota{PerSecond: 1}, extra: extra} // burst: 10 spans
	if !q.Allow("p", 10) {
		t.Fatal("first 10 spans refused")
	}
	if q.Allow("p", 10) {
		t.Fatal("bucket did not refuse")
	}
	if extra.seen != 10 {
		t.Errorf("extension counted %d spans, want 10", extra.seen)
	}
}
