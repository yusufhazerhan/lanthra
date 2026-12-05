package store

// Sampling support (F12.8, F12.9; docs/12 §6). Every trace keeps its flow_runs row, the
// counting layer: counts, error rates and verification stay exact whatever is sampled. Tail
// sampling only removes the raw spans of traces it drops and remembers the decision, so pieces
// that arrive later (a browser beacon) are dropped too. Head sampling (the app keeps 1 trace
// in N) is corrected with each run's weight, and such counts are marked estimated.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const samplingMigration = `ALTER TABLE flow_runs ADD COLUMN weight REAL NOT NULL DEFAULT 1;
CREATE TABLE dropped_traces (
	project_id TEXT NOT NULL,
	env        TEXT NOT NULL,
	trace_id   TEXT NOT NULL,
	ts_us      INTEGER NOT NULL,
	PRIMARY KEY (project_id, env, trace_id)
);
CREATE INDEX dropped_traces_ts ON dropped_traces(ts_us);`

// TraceDropped reports whether tail sampling already dropped this trace.
func (s *SQLite) TraceDropped(ctx context.Context, project, env, traceID string) (bool, error) {
	var one int
	err := s.w.QueryRowContext(ctx, `SELECT 1 FROM dropped_traces WHERE project_id = ? AND env = ? AND trace_id = ?`, project, env, traceID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// DropTrace records the decision and deletes the trace's raw spans and exceptions. Its flow
// run stays (counts), and so do occurrences (errors are never dropped anyway).
func (s *SQLite) DropTrace(ctx context.Context, project, env, traceID string, ts time.Time) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO dropped_traces VALUES (?,?,?,?)`, project, env, traceID, ts.UnixMicro()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM spans WHERE trace_id = ? AND project_id = ? AND env = ?`, traceID, project, env); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM exceptions WHERE trace_id = ? AND project_id = ? AND env = ?`, traceID, project, env); err != nil {
		return err
	}
	return tx.Commit()
}

// SamplingFacts is what the tail-sampling rules need to know about a run's flow.
type SamplingFacts struct {
	FirstOfShape  bool  // no earlier run has this shape: a new variant of the flow
	KeptBefore    int   // runs of this flow kept earlier in the same hour as this run
	P95US         int64 // flow's p95 duration over the last 24 h (0 if too few runs)
	AwaitingCheck bool  // an issue of this flow waits for verification
}

// SamplingFacts looks at the run's flow as of the run's own start, so decisions made in start
// order give the hourly floor to the first runs of each hour.
func (s *SQLite) SamplingFacts(ctx context.Context, project, env, flowID, shapeID string, runStart, now time.Time) (SamplingFacts, error) {
	var f SamplingFacts
	start := runStart.UnixMicro()
	hour := runStart.Truncate(time.Hour).UnixMicro()
	day := now.Add(-24 * time.Hour).UnixMicro()
	err := s.w.QueryRowContext(ctx, `SELECT
		NOT EXISTS (SELECT 1 FROM flow_runs WHERE project_id = ?1 AND env = ?2 AND flow_id = ?3 AND shape_id = ?4 AND ts_us < ?6),
		(SELECT COUNT(*) FROM flow_runs r WHERE r.project_id = ?1 AND r.env = ?2 AND r.flow_id = ?3 AND r.ts_us >= ?5 AND r.ts_us < ?6
			AND NOT EXISTS (SELECT 1 FROM dropped_traces d WHERE d.project_id = r.project_id AND d.env = r.env AND d.trace_id = r.trace_id)),
		EXISTS (SELECT 1 FROM issues i JOIN occurrences o ON o.project_id = i.project_id AND o.env = i.env AND o.issue_id = i.issue_id
			WHERE i.project_id = ?1 AND i.env = ?2 AND o.flow_id = ?3 AND i.state IN (?7, ?8))`,
		project, env, flowID, shapeID, hour, start, StateAwaiting, StateSent).Scan(&f.FirstOfShape, &f.KeptBefore, &f.AwaitingCheck)
	if err != nil {
		return f, err
	}
	var n int
	if err := s.w.QueryRowContext(ctx, `SELECT COUNT(*) FROM flow_runs WHERE project_id = ? AND env = ? AND flow_id = ? AND ts_us >= ?`,
		project, env, flowID, day).Scan(&n); err != nil {
		return f, err
	}
	if n >= 20 { // a p95 from fewer runs says little
		err = s.w.QueryRowContext(ctx, `SELECT duration_us FROM flow_runs WHERE project_id = ? AND env = ? AND flow_id = ? AND ts_us >= ?
			ORDER BY duration_us LIMIT 1 OFFSET ?`, project, env, flowID, day, n*95/100).Scan(&f.P95US)
	}
	return f, err
}

// DroppedCount is how many traces tail sampling dropped since t (for /readyz).
func (s *SQLite) DroppedCount(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.r.QueryRowContext(ctx, `SELECT COUNT(*) FROM dropped_traces WHERE ts_us >= ?`, since.UnixMicro()).Scan(&n)
	return n, err
}

// StepPercentile is the pct-th percentile duration of one step of a flow shape over runs since t (per execution for
// repeated steps is the caller's business), and how many runs it rests on. seq -1 means the whole
// run. Used to tell a step that is slow in general from one slow run (docs/08 §2.3).
func (s *SQLite) StepPercentile(ctx context.Context, project, env, flowID, shapeID string, seq, pct int, since time.Time) (int64, int, error) {
	expr := `duration_us`
	args := []any{}
	if seq >= 0 {
		expr = `CAST(json_extract(step_durations, ?) AS INTEGER)`
		args = append(args, fmt.Sprintf(`$."%d"`, seq))
	}
	args = append(args, project, env, flowID, shapeID, since.UnixMicro())
	where := ` FROM flow_runs WHERE project_id = ? AND env = ? AND flow_id = ? AND shape_id = ? AND ts_us >= ?`
	var n int
	if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*)`+where, args[len(args)-5:]...).Scan(&n); err != nil || n == 0 {
		return 0, n, err
	}
	var v int64
	err := s.r.QueryRowContext(ctx, `SELECT `+expr+` AS d`+where+` ORDER BY d LIMIT 1 OFFSET ?`, append(args, (n-1)*pct/100)...).Scan(&v)
	return v, n, err
}
