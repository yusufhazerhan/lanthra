package store

// Deleting one person's data (F12.12, docs/11 §7): every trace that carries their session or
// hashed user id goes, with its exceptions, flow runs and issue occurrences. Issues themselves
// stay: their number, state and history are the team's, not the person's.

import (
	"context"
	"database/sql"
	"fmt"
)

// EraseResult says what was removed.
type EraseResult struct {
	Traces     int   `json:"traces"`
	Spans      int64 `json:"spans"`
	Exceptions int64 `json:"exceptions"`
}

// EraseBy deletes a project's traces (every environment) linked to a browser session id
// (by = "session") or a hashed end-user id (by = "user").
func (s *SQLite) EraseBy(ctx context.Context, project, by, value string) (EraseResult, error) {
	var attr string
	switch by {
	case "session":
		attr = "lanthra.session"
	case "user":
		attr = "enduser.id"
	default:
		return EraseResult{}, fmt.Errorf("silme ölçütü %q bilinmiyor", by)
	}
	var res EraseResult
	if value == "" {
		return res, nil
	}
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE IF NOT EXISTS erase_traces (trace_id TEXT PRIMARY KEY)`); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM erase_traces`); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO erase_traces
		SELECT DISTINCT trace_id FROM spans WHERE project_id = ? AND json_extract(attrs, '$."`+attr+`"') = ?`, project, value); err != nil {
		return res, err
	}
	if by == "session" {
		// Runs and occurrences also carry the session; catch traces whose spans are already gone.
		for _, t := range []string{"flow_runs", "occurrences"} {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO erase_traces SELECT trace_id FROM `+t+` WHERE project_id = ? AND session_id = ?`, project, value); err != nil {
				return res, err
			}
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM erase_traces`).Scan(&res.Traces); err != nil {
		return res, err
	}
	del := func(q string) (int64, error) {
		r, err := tx.ExecContext(ctx, q, project)
		if err != nil {
			return 0, err
		}
		return r.RowsAffected()
	}
	if res.Spans, err = del(`DELETE FROM spans WHERE project_id = ? AND trace_id IN (SELECT trace_id FROM erase_traces)`); err != nil {
		return res, err
	}
	if res.Exceptions, err = del(`DELETE FROM exceptions WHERE project_id = ? AND trace_id IN (SELECT trace_id FROM erase_traces)`); err != nil {
		return res, err
	}
	if _, err = del(`DELETE FROM flow_runs WHERE project_id = ? AND trace_id IN (SELECT trace_id FROM erase_traces)`); err != nil {
		return res, err
	}
	if _, err = del(`DELETE FROM occurrences WHERE project_id = ? AND trace_id IN (SELECT trace_id FROM erase_traces)`); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM erase_traces`); err != nil {
		return res, err
	}
	return res, tx.Commit()
}

// DB exposes the read handle for tests and diagnostics that need raw SQL.
func (s *SQLite) DB() *sql.DB { return s.r }
