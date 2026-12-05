package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDispatchAndFixReportTransitions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if err := s.SaveOccurrence(ctx, "p", "yerel", "aa000000000000000000000000000000", occ("22222222222222222222222222222222", time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordDispatch(ctx, "p", "yerel", 1, "baglanti", "kupon alanına dikkat"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFixAttempted(ctx, "p", "yerel", 1, "tekil_anahtar kontrolü eklendi", []string{"app/api/siparis/route.ts"}, ""); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Issue(ctx, "p", "yerel", 1, time.Now(), 1)
	if d.State != StateAwaiting {
		t.Errorf("state = %s, want %s", d.State, StateAwaiting)
	}
	ds, err := s.Dispatches(ctx, "p", "yerel", 1)
	if err != nil || len(ds) != 2 || ds[0].Via != "baglanti" || ds[0].Note != "kupon alanına dikkat" || ds[1].Via != "ajan" || ds[1].Files[0] != "app/api/siparis/route.ts" {
		t.Fatalf("dispatches = %+v %v", ds, err)
	}
	// Ignored issues are not sent.
	if err := s.SetIssueState(ctx, "p", "yerel", 1, StateIgnored, "", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordDispatch(ctx, "p", "yerel", 1, "kopya", ""); !errors.Is(err, ErrBadTransition) {
		t.Errorf("dispatch of ignored issue err = %v", err)
	}
	if err := s.RecordDispatch(ctx, "p", "yerel", 7, "kopya", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing issue err = %v", err)
	}
}
