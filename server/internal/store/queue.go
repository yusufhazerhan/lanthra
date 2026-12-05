package store

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

// Queue is the bounded write queue (F1.15): ingest offers batches without blocking; one
// goroutine merges them and writes in groups. When full, Offer returns false and ingest
// answers 503 + Retry-After so exporters retry instead of losing data.
type Queue struct {
	store    Store
	in       chan model.Batch
	maxSpans int
	every    time.Duration
	log      *slog.Logger
	wg       sync.WaitGroup
}

// NewQueue creates a queue holding up to capacity batches.
func NewQueue(s Store, capacity int, log *slog.Logger) *Queue {
	return &Queue{store: s, in: make(chan model.Batch, capacity), maxSpans: 2000, every: 200 * time.Millisecond, log: log}
}

// Offer enqueues b without blocking.
func (q *Queue) Offer(b model.Batch) bool {
	select {
	case q.in <- b:
		return true
	default:
		return false
	}
}

// Fill returns how full the queue is, 0..1 (health endpoint).
func (q *Queue) Fill() float64 { return float64(len(q.in)) / float64(cap(q.in)) }

// Start launches the writer goroutine. It writes until ctx is done, then drains what is left
// (graceful shutdown); Wait blocks until that has finished.
func (q *Queue) Start(ctx context.Context) {
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		q.run(ctx)
	}()
}

func (q *Queue) run(ctx context.Context) {
	t := time.NewTicker(q.every)
	defer t.Stop()
	var pending model.Batch
	flush := func() {
		if len(pending.Spans) == 0 && len(pending.Exceptions) == 0 && len(pending.Services) == 0 {
			return
		}
		wctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := q.store.Write(wctx, pending); err != nil {
			q.log.Error("yazma başarısız", "hata", err, "span", len(pending.Spans))
		}
		pending = model.Batch{}
	}
	add := func(b model.Batch) {
		pending.Spans = append(pending.Spans, b.Spans...)
		pending.Exceptions = append(pending.Exceptions, b.Exceptions...)
		pending.Services = append(pending.Services, b.Services...)
		if len(pending.Spans) >= q.maxSpans {
			flush()
		}
	}
	for {
		select {
		case b := <-q.in:
			add(b)
		case <-t.C:
			flush()
		case <-ctx.Done():
			for {
				select {
				case b := <-q.in:
					add(b)
				default:
					flush()
					return
				}
			}
		}
	}
}

// Wait blocks until the writer has drained and returned.
func (q *Queue) Wait() { q.wg.Wait() }
