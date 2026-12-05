package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Dispatch is one hand-off of an issue to an agent, or the agent's report back (F7, F9).
type Dispatch struct {
	TS      time.Time `json:"ts"`
	Via     string    `json:"via"` // baglanti, vscode, kopya, mcp, kopru; "ajan" for mark_fix_attempted
	Note    string    `json:"note,omitempty"`
	Summary string    `json:"summary,omitempty"`
	Files   []string  `json:"files,omitempty"`
	Commit  string    `json:"commit,omitempty"`
}

const dispatchMigration = `CREATE TABLE dispatches (
	project_id TEXT NOT NULL,
	env        TEXT NOT NULL,
	issue_id   TEXT NOT NULL,
	ts_us      INTEGER NOT NULL,
	via        TEXT NOT NULL,
	note       TEXT NOT NULL DEFAULT '',
	summary    TEXT NOT NULL DEFAULT '',
	files      TEXT NOT NULL DEFAULT '[]',
	commit_id  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX dispatches_issue ON dispatches(project_id, env, issue_id, ts_us);`

// RecordDispatch notes that the issue was handed to an agent and moves it to "Gönderildi"
// (from Yeni, Tekrarladı, or again from Gönderildi/Düzeltme bekleniyor when re-sent).
func (s *SQLite) RecordDispatch(ctx context.Context, project, env string, shortID int, via, note string) error {
	return s.dispatchTx(ctx, project, env, shortID, func(tx *sql.Tx, id, from string, now int64) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO dispatches (project_id, env, issue_id, ts_us, via, note) VALUES (?,?,?,?,?,?)`,
			project, env, id, now, via, note); err != nil {
			return err
		}
		switch from {
		case StateNew, StateRegress, StateSent, StateAwaiting:
			return moveState(ctx, tx, project, env, id, from, StateSent, now, "gönderildi: "+via)
		}
		return fmt.Errorf("%w: %s durumundaki sorun gönderilmez", ErrBadTransition, from)
	})
}

// MarkFixAttempted records the agent's report and moves the issue to "Düzeltme bekleniyor".
// Verification (F9) then watches real traffic; this call never marks anything verified.
func (s *SQLite) MarkFixAttempted(ctx context.Context, project, env string, shortID int, summary string, files []string, commit string) error {
	return s.dispatchTx(ctx, project, env, shortID, func(tx *sql.Tx, id, from string, now int64) error {
		filesJSON, _ := json.Marshal(files)
		if _, err := tx.ExecContext(ctx, `INSERT INTO dispatches VALUES (?,?,?,?,?,?,?,?,?)`,
			project, env, id, now, "ajan", "", summary, string(filesJSON), commit); err != nil {
			return err
		}
		switch from {
		case StateNew, StateRegress, StateSent, StateAwaiting:
			return moveState(ctx, tx, project, env, id, from, StateAwaiting, now, "ajan düzeltmeyi bitirdiğini bildirdi")
		}
		return fmt.Errorf("%w: %s durumundaki sorun için düzeltme bildirilemez", ErrBadTransition, from)
	})
}

// Dispatches lists an issue's hand-offs, oldest first.
func (s *SQLite) Dispatches(ctx context.Context, project, env string, shortID int) ([]Dispatch, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT d.ts_us, d.via, d.note, d.summary, d.files, d.commit_id FROM dispatches d
		JOIN issues i ON i.project_id = d.project_id AND i.env = d.env AND i.issue_id = d.issue_id
		WHERE d.project_id = ? AND d.env = ? AND i.short_id = ? ORDER BY d.ts_us`, project, env, shortID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dispatch{}
	for rows.Next() {
		var d Dispatch
		var ts int64
		var files string
		if err := rows.Scan(&ts, &d.Via, &d.Note, &d.Summary, &files, &d.Commit); err != nil {
			return nil, err
		}
		d.TS = time.UnixMicro(ts).UTC()
		_ = json.Unmarshal([]byte(files), &d.Files)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *SQLite) dispatchTx(ctx context.Context, project, env string, shortID int, fn func(tx *sql.Tx, id, from string, now int64) error) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, from string
	err = tx.QueryRowContext(ctx, `SELECT issue_id, state FROM issues WHERE project_id = ? AND env = ? AND short_id = ?`, project, env, shortID).Scan(&id, &from)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	now := time.Now().UnixMicro()
	if err := fn(tx, id, from, now); err != nil {
		return err
	}
	var to, kind, title string
	if err := tx.QueryRowContext(ctx, `SELECT state, kind, title_technical FROM issues WHERE project_id = ? AND env = ? AND issue_id = ?`,
		project, env, id).Scan(&to, &kind, &title); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if to != from {
		s.emit(IssueChange{Project: project, Env: env, ShortID: shortID, Kind: kind, Title: title, From: from, To: to, At: time.UnixMicro(now)})
	}
	return nil
}

func moveState(ctx context.Context, tx *sql.Tx, project, env, id, from, to string, now int64, reason string) error {
	if from == to {
		return logState(ctx, tx, project, env, id, now, from, to, reason)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE issues SET state = ?, state_changed = ? WHERE project_id = ? AND env = ? AND issue_id = ?`,
		to, now, project, env, id); err != nil {
		return err
	}
	return logState(ctx, tx, project, env, id, now, from, to, reason)
}
