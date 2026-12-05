// Package engine runs flow extraction incrementally (F3.9).
//
// Spans of one trace arrive in pieces: the server exporter batches every few seconds and the
// browser sends its events separately. The engine therefore waits until a trace has been
// quiet for a moment, then (re)builds its run. A trace that receives more spans later is
// simply processed again; SaveFlowRun replaces the old run.
package engine

import (
	"context"
	"log/slog"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// Engine turns stored traces into flow runs.
type Engine struct {
	Store store.Store
	Log   *slog.Logger
	// Quiet is how long a trace must receive no spans before it is processed. Default 3 s.
	Quiet time.Duration
	// Every is the polling interval. Default 1 s.
	Every time.Duration
	// Backfill is how far back to (re)process at start-up. Default 24 h.
	Backfill time.Duration
	Now      func() time.Time
	// Sampling is tail sampling (server mode). Zero value: keep every trace.
	Sampling Sampling
	// Thresholds for slowness issues; zero value: docs/08 defaults.
	Thresholds issues.Thresholds
	// Uploads holds source maps uploaded for production builds (optional).
	Uploads symbolicate.Uploads

	watermark store.Cursor
	resolver  symbolicate.Resolver
	pending   map[string]pendingRun // runs waiting for a sampling decision
}

// Run processes until ctx is done.
func (e *Engine) Run(ctx context.Context) {
	if e.Quiet == 0 {
		e.Quiet = 3 * time.Second
	}
	if e.Every == 0 {
		e.Every = time.Second
	}
	if e.Backfill == 0 {
		e.Backfill = 24 * time.Hour
	}
	if e.Now == nil {
		e.Now = time.Now
	}
	e.watermark = store.Cursor{US: e.Now().Add(-e.Backfill).UnixMicro()}
	t := time.NewTicker(e.Every)
	defer t.Stop()
	for {
		if _, err := e.Tick(ctx); err != nil && ctx.Err() == nil {
			e.Log.Warn("akış motoru", "hata", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick processes every trace that became quiet since the last tick. It returns how many
// traces it turned into runs. Exported for tests and for a full recompute command.
func (e *Engine) Tick(ctx context.Context) (int, error) {
	if e.Now == nil {
		e.Now = time.Now
	}
	e.Sampling.defaults()
	if e.resolver.Uploads == nil && e.Uploads != nil {
		e.resolver.Uploads = e.Uploads
	}
	before := e.Now().Add(-e.Quiet).UnixMicro()
	done := 0
	for {
		ids, next, err := e.Store.TracesIngestedBetween(ctx, e.watermark, before, 500)
		if err != nil {
			return done, err
		}
		for _, id := range ids {
			spans, exs, err := e.Store.Trace(ctx, id)
			if err != nil {
				return done, err
			}
			if e.Sampling.active() && len(spans) > 0 {
				// A piece that arrived after the trace was dropped goes the same way; rebuilding
				// the run from it would replace the full run with a fragment.
				gone, err := e.Store.TraceDropped(ctx, spans[0].ProjectID, spans[0].Env, id)
				if err != nil {
					return done, err
				}
				if gone {
					if err := e.Store.DropTrace(ctx, spans[0].ProjectID, spans[0].Env, id, spans[0].Start); err != nil {
						return done, err
					}
					continue
				}
			}
			run, ok := flows.Extract(spans, exs)
			if !ok {
				continue
			}
			if err := e.Store.SaveFlowRun(ctx, run); err != nil {
				return done, err
			}
			if err := e.issue(ctx, run, spans, exs); err != nil {
				return done, err
			}
			e.note(run, e.Now())
			done++
		}
		e.watermark = next
		if len(ids) < 500 {
			if e.Sampling.active() {
				if _, err := e.settle(ctx, e.Now()); err != nil {
					return done, err
				}
			}
			// Verification runs on every tick: clean runs that just arrived may complete it.
			verified, err := e.Store.VerifyAwaiting(ctx)
			for _, v := range verified {
				if e.Log != nil {
					e.Log.Info("düzeltme doğrulandı", "sorun", v)
				}
			}
			return done, err
		}
	}
}

// issue derives the run's root-cause occurrence (F5) and records it; a run that no longer
// fails removes its old occurrence.
func (e *Engine) issue(ctx context.Context, run flows.Run, spans []model.Span, exs []model.Exception) error {
	byService, def, err := e.Store.ServiceRoots(ctx, run.ProjectID, run.Env)
	if err != nil {
		return err
	}
	roots := func(svc string) symbolicate.Roots {
		r, ok := byService[svc]
		if !ok || r.AppRoot == "" {
			r = def
		}
		r.Project, r.Release = run.ProjectID, run.ReleaseID
		return r
	}
	occ := issues.Derive(run, spans, exs, roots, &e.resolver, issues.Options{Dev: run.Env == "yerel"})
	if occ == nil {
		// No error: is the run slow (F8)? An error always wins; a broken run's timing says little.
		since := e.Now().Add(-24 * time.Hour)
		stats := func(seq, pct int) (int64, int) {
			v, n, err := e.Store.StepPercentile(ctx, run.ProjectID, run.Env, run.FlowID, run.ShapeID, seq, pct, since)
			if err != nil {
				return 0, 0
			}
			return v, n
		}
		occ = issues.DerivePerf(run, stats, issues.PerfOptions{Dev: run.Env == "yerel", Thresholds: e.Thresholds})
	}
	return e.Store.SaveOccurrence(ctx, run.ProjectID, run.Env, run.TraceID, occ)
}

// Reset makes the next tick reprocess everything since t (full recompute, F3.9).
func (e *Engine) Reset(t time.Time) { e.watermark = store.Cursor{US: t.UnixMicro()} }
