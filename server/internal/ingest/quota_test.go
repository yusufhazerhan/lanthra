package ingest

import (
	"testing"
	"time"
)

func TestQuotaPerProject(t *testing.T) {
	now := time.Unix(0, 0)
	q := &Quota{PerSecond: 10, now: func() time.Time { return now }}
	if !q.Allow("a", 100) { // burst: ten seconds' worth
		t.Fatal("burst refused")
	}
	if q.Allow("a", 1) {
		t.Fatal("over quota allowed")
	}
	if !q.Allow("b", 50) {
		t.Fatal("one project's flood blocked another")
	}
	now = now.Add(2 * time.Second)
	if !q.Allow("a", 20) || q.Allow("a", 1) {
		t.Error("refill is not 10 spans/s")
	}
	if q.Rejected.Load() != 2 {
		t.Errorf("rejected = %d", q.Rejected.Load())
	}
	var off *Quota
	if !off.Allow("x", 1_000_000) {
		t.Error("nil quota limited")
	}
}
