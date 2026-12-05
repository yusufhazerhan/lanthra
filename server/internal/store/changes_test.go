package store

import (
	"context"
	"testing"
	"time"
)

// Every transition reaches the listener once, after commit, in order (docs/04 §15).
func TestIssueChangesReachListener(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	var got []IssueChange
	s.OnIssueChange(func(c IssueChange) { got = append(got, c) })
	const id = "22222222222222222222222222222222"
	now := time.Now().UTC()

	save := func(trace string, ts time.Time) {
		t.Helper()
		if err := s.SaveOccurrence(ctx, "p", "canli", trace, occ(id, ts)); err != nil {
			t.Fatal(err)
		}
	}
	save("a1000000000000000000000000000000", now)
	save("a2000000000000000000000000000000", now.Add(time.Millisecond)) // same issue again: no change
	if err := s.RecordDispatch(ctx, "p", "canli", 1, "kopya", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFixAttempted(ctx, "p", "canli", 1, "düzeltildi", nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetIssueState(ctx, "p", "canli", 1, StateVerified, "3 temiz çalıştırma", false); err != nil {
		t.Fatal(err)
	}
	save("a3000000000000000000000000000000", time.Now().Add(time.Minute))

	want := [][2]string{{"", StateNew}, {StateNew, StateSent}, {StateSent, StateAwaiting}, {StateAwaiting, StateVerified}, {StateVerified, StateRegress}}
	if len(got) != len(want) {
		t.Fatalf("changes = %+v", got)
	}
	for i, w := range want {
		c := got[i]
		if c.From != w[0] || c.To != w[1] || c.Project != "p" || c.Env != "canli" || c.ShortID != 1 || c.Title != "TypeError: x" || c.At.IsZero() {
			t.Errorf("change %d = %+v, want %s → %s", i, c, w[0], w[1])
		}
	}

	s.OnIssueChange(nil)
	if err := s.SetIssueState(ctx, "p", "canli", 1, StateIgnored, "", true); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Errorf("listener still called after removal: %+v", got[len(want):])
	}
}
