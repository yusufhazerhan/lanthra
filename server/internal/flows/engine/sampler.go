package engine

// Tail sampling (F12.9, docs/12 §6.2). The decision waits until a trace has been quiet for
// DecideAfter, so late pieces (a slow span, a browser beacon) are part of it. Rules in order:
// error → keep; an issue of the flow waits for verification → keep; slow (over the absolute
// threshold or the flow's p95) → keep; new shape → keep; fewer than Floor runs of the flow kept
// this hour → keep; otherwise keep with BaseRate probability, decided by trace id. A dropped
// trace keeps its flow run (the counting layer) and loses its raw spans.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
)

// Sampling configures tail sampling. The zero value (Enabled false) keeps everything.
type Sampling struct {
	Enabled     bool
	BaseRate    float64       // share of ordinary traces kept; default 0.05
	Floor       int           // runs kept per flow per hour regardless; default 10
	SlowUS      int64         // always keep runs at least this slow; default 3 s
	DecideAfter time.Duration // quiet time before deciding; default 30 s
	// Rate, when set, gives a project its own share of ordinary traces kept, also while
	// Enabled is false: a value in (0, 1) samples that project at that rate, anything else
	// leaves it to the server's setting (limits set by a program that embeds the server, docs/04 §15).
	Rate func(project string) float64
}

// active reports whether any trace may be sampled.
func (s *Sampling) active() bool { return s.Enabled || s.Rate != nil }

// rateFor is the share of project's ordinary traces kept; 1 keeps them all.
func (s *Sampling) rateFor(project string) float64 {
	if s.Rate != nil {
		if r := s.Rate(project); r > 0 && r < 1 {
			return r
		}
	}
	if s.Enabled {
		return s.BaseRate
	}
	return 1
}

func (s *Sampling) defaults() {
	if !s.active() {
		return
	}
	if s.BaseRate <= 0 || s.BaseRate > 1 {
		s.BaseRate = 0.05
	}
	if s.Floor <= 0 {
		s.Floor = 10
	}
	if s.SlowUS <= 0 {
		s.SlowUS = 3_000_000
	}
	if s.DecideAfter <= 0 {
		s.DecideAfter = 30 * time.Second
	}
}

type pendingRun struct {
	run     flows.Run
	updated time.Time
}

// Decision reasons, for logs and tests.
const (
	KeepError    = "hata"
	KeepAwaiting = "dogrulama"
	KeepSlow     = "yavas"
	KeepNewShape = "yeni_sekil"
	KeepFloor    = "taban"
	KeepRate     = "oran"
	Drop         = "atildi"
)

// inRate keeps a fixed share of traces, chosen by trace id so a repeat decision agrees.
func inRate(traceID string, rate float64) bool {
	h := sha256.Sum256([]byte(traceID))
	return float64(binary.BigEndian.Uint32(h[:4]))/float64(^uint32(0)) < rate
}

// decide applies the rules to one run whose trace went quiet.
func (e *Engine) decide(ctx context.Context, r flows.Run, now time.Time) (string, error) {
	if r.Outcome == "hata" {
		return KeepError, nil
	}
	rate := e.Sampling.rateFor(r.ProjectID)
	if rate >= 1 {
		return KeepRate, nil
	}
	f, err := e.Store.SamplingFacts(ctx, r.ProjectID, r.Env, r.FlowID, r.ShapeID, r.Start, now)
	if err != nil {
		return "", err
	}
	switch {
	case f.AwaitingCheck:
		return KeepAwaiting, nil
	case r.DurationUS >= e.Sampling.SlowUS || (f.P95US > 0 && r.DurationUS > f.P95US):
		return KeepSlow, nil
	case f.FirstOfShape:
		return KeepNewShape, nil
	case f.KeptBefore < e.Sampling.Floor:
		return KeepFloor, nil
	case inRate(r.TraceID, rate):
		return KeepRate, nil
	}
	return Drop, nil
}

// note remembers a run for a later decision; called each time the trace is (re)processed.
func (e *Engine) note(r flows.Run, now time.Time) {
	if !e.Sampling.active() {
		return
	}
	if e.pending == nil {
		e.pending = map[string]pendingRun{}
	}
	e.pending[r.TraceID] = pendingRun{run: r, updated: now}
}

// settle decides every pending run that has been quiet long enough. It returns how many
// traces were dropped.
func (e *Engine) settle(ctx context.Context, now time.Time) (int, error) {
	dropped := 0
	// Oldest first: the hourly floor then goes to the first runs of the hour.
	var ready []string
	for id, p := range e.pending {
		if now.Sub(p.updated) >= e.Sampling.DecideAfter {
			ready = append(ready, id)
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		return e.pending[ready[i]].run.Start.Before(e.pending[ready[j]].run.Start)
	})
	for _, id := range ready {
		p := e.pending[id]
		why, err := e.decide(ctx, p.run, now)
		if err != nil {
			return dropped, err
		}
		if why == Drop {
			if err := e.Store.DropTrace(ctx, p.run.ProjectID, p.run.Env, id, p.run.Start); err != nil {
				return dropped, err
			}
			dropped++
		}
		delete(e.pending, id)
	}
	return dropped, nil
}
