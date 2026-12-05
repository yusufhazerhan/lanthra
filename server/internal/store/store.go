// Package store defines Lanthra's storage interface (F1.13). The local implementation is
// pure-Go SQLite (F0.8 decision); another backend can implement the same interface.
// Nothing backend-specific may leak through this interface.
package store

import (
	"context"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// TraceSummary is one row of the "recent traces" list.
type TraceSummary struct {
	TraceID    string    `json:"trace_id"`
	Service    string    `json:"service"`
	Root       string    `json:"root"`
	Route      string    `json:"route,omitempty"`
	Method     string    `json:"method,omitempty"`
	HTTPStatus int       `json:"http_status,omitempty"`
	Start      time.Time `json:"start"`
	DurationUS int64     `json:"duration_us"`
	SpanCount  int       `json:"span_count"`
	HasError   bool      `json:"has_error"`
}

// Stats describes the store for health endpoints.
type Stats struct {
	Spans      int64     `json:"spans"`
	Exceptions int64     `json:"exceptions"`
	LastWrite  time.Time `json:"last_write"`
	SizeBytes  int64     `json:"size_bytes"`
}

// Store is the storage interface.
type Store interface {
	Write(ctx context.Context, b model.Batch) error
	RecentTraces(ctx context.Context, project, env string, limit int) ([]TraceSummary, error)
	Trace(ctx context.Context, traceID string) ([]model.Span, []model.Exception, error)
	DeleteBefore(ctx context.Context, t time.Time) (int64, error)
	DeleteProjectBefore(ctx context.Context, project string, t time.Time) (int64, error)
	Stats(ctx context.Context) (Stats, error)
	Close() error

	// Flows (F3).
	TracesIngestedBetween(ctx context.Context, after Cursor, beforeUS int64, limit int) ([]string, Cursor, error)
	SaveFlowRun(ctx context.Context, r flows.Run) error
	Flows(ctx context.Context, project, env string, now time.Time) ([]FlowSummary, error)
	Flow(ctx context.Context, project, env, flowID string, now time.Time) (FlowDetail, error)

	// Issues (F5).
	ServiceRoots(ctx context.Context, project, env string) (map[string]symbolicate.Roots, symbolicate.Roots, error)
	Services(ctx context.Context, project, env string) ([]ServiceInfo, error)
	Envs(ctx context.Context, project string) ([]EnvInfo, error)
	Projects(ctx context.Context) ([]ProjectInfo, error)
	EraseBy(ctx context.Context, project, by, value string) (EraseResult, error)
	TraceDropped(ctx context.Context, project, env, traceID string) (bool, error)
	DropTrace(ctx context.Context, project, env, traceID string, ts time.Time) error
	SamplingFacts(ctx context.Context, project, env, flowID, shapeID string, runStart, now time.Time) (SamplingFacts, error)
	DroppedCount(ctx context.Context, since time.Time) (int, error)
	StepPercentile(ctx context.Context, project, env, flowID, shapeID string, seq, pct int, since time.Time) (int64, int, error)
	SaveOccurrence(ctx context.Context, project, env, traceID string, o *issues.Occurrence) error
	Issues(ctx context.Context, project, env string, now time.Time) ([]IssueSummary, error)
	Issue(ctx context.Context, project, env string, shortID int, now time.Time, occLimit int) (IssueDetail, error)
	SetIssueState(ctx context.Context, project, env string, shortID int, to, reason string, manual bool) error

	// Dispatch (F7).
	RecordDispatch(ctx context.Context, project, env string, shortID int, via, note string) error
	MarkFixAttempted(ctx context.Context, project, env string, shortID int, summary string, files []string, commit string) error
	Dispatches(ctx context.Context, project, env string, shortID int) ([]Dispatch, error)

	// Verification (F9).
	IssueEvidence(ctx context.Context, project, env string, shortID int) (Evidence, error)
	VerifyAwaiting(ctx context.Context) ([]string, error)
}
