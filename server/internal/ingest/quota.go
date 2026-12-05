package ingest

// Per-project ingest quota (F12.13, docs/12 §8): one noisy project must not drown the others or
// fill the disk. A token bucket per project, in spans per second with a burst of ten seconds.
// Over quota the request gets 429 with Retry-After; OTLP exporters retry later.

import (
	"sync"
	"sync/atomic"
	"time"
)

// Limiter decides whether a project may send n more spans now.
type Limiter interface {
	Allow(project string, n int) bool
}

// Quota limits spans per second per project. A nil *Quota or zero rate allows everything.
type Quota struct {
	PerSecond float64
	Rejected  atomic.Int64

	mu      sync.Mutex
	buckets map[string]*bucket
	now     func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// Allow takes n spans from the project's bucket, or reports that it is over quota.
func (q *Quota) Allow(project string, n int) bool {
	if q == nil || q.PerSecond <= 0 || n == 0 {
		return true
	}
	now := time.Now()
	if q.now != nil {
		now = q.now()
	}
	burst := q.PerSecond * 10
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.buckets == nil {
		q.buckets = map[string]*bucket{}
	}
	b, ok := q.buckets[project]
	if !ok {
		b = &bucket{tokens: burst, last: now}
		q.buckets[project] = b
	}
	b.tokens = min(burst, b.tokens+now.Sub(b.last).Seconds()*q.PerSecond)
	b.last = now
	if b.tokens < float64(n) {
		q.Rejected.Add(int64(n))
		return false
	}
	b.tokens -= float64(n)
	return true
}
