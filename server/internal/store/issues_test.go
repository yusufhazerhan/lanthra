package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/issues"
)

func occ(id string, ts time.Time) *issues.Occurrence {
	return &issues.Occurrence{IssueID: id, Kind: issues.KindError, ErrorType: "TypeError", Title: "TypeError: x",
		StepTechnical: "GET /api/urunler/[id]", StepKind: "istek", FlowID: "f1", FailedSeq: 1, TS: ts, SessionID: "s1",
		Symbolication: "tam"}
}

func TestOccurrencesCountAndRegression(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	now := time.Now().UTC()
	const id = "11111111111111111111111111111111"

	// 50 runs of the same failure: one issue, 50 occurrences; reprocessing a trace does not add one.
	for i := 0; i < 50; i++ {
		tr := string(rune('a'+i%26)) + string(rune('a'+i/26)) + "000000000000000000000000000000"
		if err := s.SaveOccurrence(ctx, "p", "yerel", tr, occ(id, now.Add(time.Duration(i)*time.Millisecond))); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveOccurrence(ctx, "p", "yerel", "aa000000000000000000000000000000", occ(id, now)); err != nil {
		t.Fatal(err)
	}
	list, err := s.Issues(ctx, "p", "yerel", now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Count != 50 || list[0].ShortID != 1 || list[0].State != StateNew || list[0].Sessions24h != 1 {
		t.Fatalf("list = %+v", list)
	}

	// Manual: only "Yok sayıldı" <-> "Yeni" style moves are allowed from the panel.
	if err := s.SetIssueState(ctx, "p", "yerel", 1, StateVerified, "", true); !errors.Is(err, ErrBadTransition) {
		t.Errorf("manual Yeni→Doğrulandı err = %v", err)
	}
	// Verification (F9) marks it verified; a later occurrence turns it into Tekrarladı.
	if err := s.SetIssueState(ctx, "p", "yerel", 1, StateVerified, "3 temiz çalıştırma", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveOccurrence(ctx, "p", "yerel", "zz000000000000000000000000000000", occ(id, time.Now().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	d, err := s.Issue(ctx, "p", "yerel", 1, time.Now().Add(2*time.Minute), 5)
	if err != nil {
		t.Fatal(err)
	}
	if d.State != StateRegress || d.Regressed != 1 || len(d.History) != 3 || len(d.Occurrences) != 5 {
		t.Errorf("after regression: state=%s regressed=%d history=%d occ=%d", d.State, d.Regressed, len(d.History), len(d.Occurrences))
	}

	// A trace that stops failing (reprocessed with nil) loses its occurrence.
	if err := s.SaveOccurrence(ctx, "p", "yerel", "zz000000000000000000000000000000", nil); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Issue(ctx, "p", "yerel", 1, time.Now().Add(2*time.Minute), 5)
	if d.Count != 50 {
		t.Errorf("count after removal = %d, want 50", d.Count)
	}
	if _, err := s.Issue(ctx, "p", "yerel", 99, time.Now(), 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing issue err = %v", err)
	}
}

// The path map of a containerised app reaches the resolver's roots, and a later batch without
// one (an older build) does not erase it (docs/07 §6.1).
func TestServiceRootsKeepPathMap(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	b := batch("dddddddddddddddddddddddddddddddd", time.Now())
	b.Services[0].AppRoot, b.Services[0].PathMap = "/app", "/src=backend"
	if err := s.Write(ctx, b); err != nil {
		t.Fatal(err)
	}
	b = batch("eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", time.Now())
	if err := s.Write(ctx, b); err != nil {
		t.Fatal(err)
	}
	by, def, err := s.ServiceRoots(ctx, "p", "yerel")
	if err != nil {
		t.Fatal(err)
	}
	if by["web"].PathMap != "/src=backend" || def.PathMap != "/src=backend" {
		t.Errorf("roots = %+v, default %+v", by["web"], def)
	}
	if other, _, _ := s.ServiceRoots(ctx, "p", "canli"); len(other) != 0 {
		t.Errorf("another env sees the service: %+v", other)
	}
}
