package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// Issue states (docs/00 §10).
// ReasonSeenAfterFix is the history reason when an issue awaiting verification happens again.
const ReasonSeenAfterFix = "düzeltmeden sonra yeniden görüldü"

const (
	StateNew      = "Yeni"
	StateSent     = "Gönderildi"
	StateAwaiting = "Düzeltme bekleniyor"
	StateVerified = "Doğrulandı"
	StateRegress  = "Tekrarladı"
	StateIgnored  = "Yok sayıldı"
)

// IssueSummary is one row of the issue list.
type IssueSummary struct {
	ShortID       int                `json:"numara"`
	IssueID       string             `json:"issue_id"`
	Kind          string             `json:"kind"`
	ErrorType     string             `json:"error_type"`
	Title         string             `json:"title"`
	Message       string             `json:"message,omitempty"`
	State         string             `json:"state"`
	StateChanged  time.Time          `json:"state_changed"`
	StepKind      string             `json:"step_kind,omitempty"`
	StepTechnical string             `json:"step,omitempty"`
	Screen        string             `json:"screen,omitempty"`
	TopFrame      *symbolicate.Frame `json:"top_frame,omitempty"`
	Symbolication string             `json:"symbolication"`
	FirstSeen     time.Time          `json:"first_seen"`
	LastSeen      time.Time          `json:"last_seen"`
	FirstRelease  string             `json:"first_release,omitempty"`
	Count         int                `json:"count"`
	Count24h      int                `json:"count_24h"`
	Sessions24h   int                `json:"sessions_24h"`
	Flows         []string           `json:"flows"`
	Regressed     int                `json:"regressed_count"`
	HTTPStatus    int                `json:"http_status,omitempty"`
	Catalog       *plain.Match       `json:"-"`
	Plain         *plain.Description `json:"plain,omitempty"` // filled by the API layer
}

// IssueDetail adds frames, the latest occurrence and the state history.
type IssueDetail struct {
	IssueSummary
	Frames      []symbolicate.Frame `json:"frames"`
	Occurrences []OccurrenceSummary `json:"occurrences"`
	History     []StateChange       `json:"history"`
}

// OccurrenceSummary is one failing run of an issue.
type OccurrenceSummary struct {
	TraceID   string         `json:"trace_id"`
	TS        time.Time      `json:"ts"`
	FlowID    string         `json:"flow_id"`
	FailedSeq int            `json:"failed_seq"`
	ReleaseID string         `json:"release_id,omitempty"`
	Request   map[string]any `json:"request,omitempty"`
}

// StateChange is one transition.
type StateChange struct {
	TS     time.Time `json:"ts"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	Reason string    `json:"reason,omitempty"`
}

// ServiceRoots returns app/repo roots per service, plus the first known roots of the project
// (browser services have none of their own; they use the app's).
func (s *SQLite) ServiceRoots(ctx context.Context, project, env string) (map[string]symbolicate.Roots, symbolicate.Roots, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT service, app_root, repo_root, path_map FROM services WHERE project_id = ? AND env = ? ORDER BY last_seen DESC`, project, env)
	if err != nil {
		return nil, symbolicate.Roots{}, err
	}
	defer rows.Close()
	out := map[string]symbolicate.Roots{}
	var def symbolicate.Roots
	for rows.Next() {
		var svc string
		var r symbolicate.Roots
		if err := rows.Scan(&svc, &r.AppRoot, &r.RepoRoot, &r.PathMap); err != nil {
			return nil, def, err
		}
		out[svc] = r
		if def.AppRoot == "" && r.AppRoot != "" {
			def = r
		}
	}
	return out, def, rows.Err()
}

// SaveOccurrence records the root cause of one trace (nil: the trace no longer fails).
// A trace has at most one occurrence, so reprocessing is safe.
func (s *SQLite) SaveOccurrence(ctx context.Context, project, env, traceID string, o *issues.Occurrence) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM occurrences WHERE project_id = ? AND env = ? AND trace_id = ?`, project, env, traceID); err != nil {
		return err
	}
	if o == nil {
		return tx.Commit()
	}
	ts := o.TS.UnixMicro()
	framesJSON, _ := json.Marshal(o.Frames)
	catalogJSON := ""
	if o.Plain != nil {
		b, _ := json.Marshal(o.Plain)
		catalogJSON = string(b)
	}
	topJSON := ""
	if o.TopFrame != nil {
		b, _ := json.Marshal(o.TopFrame)
		topJSON = string(b)
	}

	var state string
	var changed int64
	var shortID int
	var changes []IssueChange
	change := func(n int, from, to, reason string) {
		changes = append(changes, IssueChange{Project: project, Env: env, ShortID: n, Kind: o.Kind, Title: o.Title,
			From: from, To: to, Reason: reason, At: time.Now()})
	}
	err = tx.QueryRowContext(ctx, `SELECT state, state_changed, short_id FROM issues WHERE project_id = ? AND env = ? AND issue_id = ?`,
		project, env, o.IssueID).Scan(&state, &changed, &shortID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(short_id), 0) + 1 FROM issues WHERE project_id = ? AND env = ?`, project, env).Scan(&next); err != nil {
			return err
		}
		now := time.Now().UnixMicro()
		if _, err := tx.ExecContext(ctx, `INSERT INTO issues (project_id, env, issue_id, short_id, kind, error_type, title_technical, message,
			state, state_changed, step_key, step_kind, step_technical, screen_route, top_frame, frames, symbolication,
			first_seen, last_seen, first_release, catalog, http_status) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			project, env, o.IssueID, next, o.Kind, o.ErrorType, o.Title, o.Message, StateNew, now, o.StepKey, o.StepKind,
			o.StepTechnical, o.Screen, topJSON, string(framesJSON), o.Symbolication, ts, ts, o.ReleaseID, catalogJSON, o.HTTPStatus); err != nil {
			return err
		}
		if err := logState(ctx, tx, project, env, o.IssueID, now, "", StateNew, "ilk olay"); err != nil {
			return err
		}
		change(next, "", StateNew, "ilk olay")
	case err != nil:
		return err
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE issues SET
				last_seen = MAX(last_seen, ?), first_seen = MIN(first_seen, ?),
				title_technical = ?, message = ?, step_key = ?, step_kind = ?, step_technical = ?, screen_route = ?,
				top_frame = CASE WHEN ? != '' THEN ? ELSE top_frame END,
				frames = ?, symbolication = ?, catalog = ?, http_status = ?
			WHERE project_id = ? AND env = ? AND issue_id = ?`,
			ts, ts, o.Title, o.Message, o.StepKey, o.StepKind, o.StepTechnical, o.Screen, topJSON, topJSON,
			string(framesJSON), o.Symbolication, catalogJSON, o.HTTPStatus, project, env, o.IssueID); err != nil {
			return err
		}
		// The fix did not hold: back to Gönderildi so the agent gets it again (docs/07 §12.1).
		// On a live server the release that was live at the fix may still run until the fix is
		// deployed; its errors say nothing about the fix (docs/12 §11).
		oldRelease := false
		if s.Live && state == StateAwaiting && o.ReleaseID != "" {
			var fixedIn string
			_ = tx.QueryRowContext(ctx, `SELECT release_id FROM flow_runs WHERE project_id = ? AND env = ? AND ts_us <= ? AND release_id != ''
				ORDER BY ts_us DESC LIMIT 1`, project, env, changed).Scan(&fixedIn)
			oldRelease = fixedIn == o.ReleaseID
		}
		if state == StateAwaiting && ts > changed && !oldRelease {
			now := time.Now().UnixMicro()
			if err := moveState(ctx, tx, project, env, o.IssueID, state, StateSent, now, ReasonSeenAfterFix); err != nil {
				return err
			}
			change(shortID, state, StateSent, ReasonSeenAfterFix)
		}
		// A verified issue that happens again after verification has regressed (docs/00 §10).
		if state == StateVerified && ts > changed {
			now := time.Now().UnixMicro()
			if _, err := tx.ExecContext(ctx, `UPDATE issues SET state = ?, state_changed = ?, regressed_count = regressed_count + 1
				WHERE project_id = ? AND env = ? AND issue_id = ?`, StateRegress, now, project, env, o.IssueID); err != nil {
				return err
			}
			if err := logState(ctx, tx, project, env, o.IssueID, now, state, StateRegress, "doğrulandıktan sonra yeniden görüldü"); err != nil {
				return err
			}
			change(shortID, state, StateRegress, "doğrulandıktan sonra yeniden görüldü")
		}
	}

	reqJSON, _ := json.Marshal(o.Request)
	if _, err := tx.ExecContext(ctx, `INSERT INTO occurrences VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		project, env, traceID, o.IssueID, ts, o.FlowID, o.FailedSeq, o.ReleaseID, o.SessionID, o.ExceptionID, string(reqJSON)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.emit(changes...)
	return nil
}

func logState(ctx context.Context, tx *sql.Tx, project, env, id string, ts int64, from, to, reason string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO issue_states VALUES (?,?,?,?,?,?,?)`, project, env, id, ts, from, to, reason)
	return err
}

// allowedManual are the transitions a person may make from the panel; the others are driven
// by dispatch (F7) and verification (F9).
var allowedManual = map[string]map[string]bool{
	StateIgnored: {StateNew: true, StateSent: true, StateAwaiting: true, StateRegress: true, StateVerified: true},
	StateNew:     {StateIgnored: true},
}

// ErrBadTransition is returned for a state change that is not allowed.
var ErrBadTransition = errors.New("bu durum değişikliğine izin yok")

// SetIssueState changes an issue's state. manual=true limits it to user transitions.
func (s *SQLite) SetIssueState(ctx context.Context, project, env string, shortID int, to, reason string, manual bool) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, from, kind, title string
	err = tx.QueryRowContext(ctx, `SELECT issue_id, state, kind, title_technical FROM issues WHERE project_id = ? AND env = ? AND short_id = ?`,
		project, env, shortID).Scan(&id, &from, &kind, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if from == to {
		return nil
	}
	if manual && !allowedManual[to][from] {
		return fmt.Errorf("%w: %s → %s", ErrBadTransition, from, to)
	}
	now := time.Now().UnixMicro()
	if _, err := tx.ExecContext(ctx, `UPDATE issues SET state = ?, state_changed = ? WHERE project_id = ? AND env = ? AND issue_id = ?`,
		to, now, project, env, id); err != nil {
		return err
	}
	if err := logState(ctx, tx, project, env, id, now, from, to, reason); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.emit(IssueChange{Project: project, Env: env, ShortID: shortID, Kind: kind, Title: title,
		From: from, To: to, Reason: reason, At: time.UnixMicro(now)})
	return nil
}

const issueCols = `issue_id, short_id, kind, error_type, title_technical, message, state, state_changed, step_kind,
	step_technical, screen_route, top_frame, symbolication, first_seen, last_seen, first_release, regressed_count,
	catalog, http_status`

func (s *SQLite) scanIssue(ctx context.Context, row interface{ Scan(...any) error }, project, env string, now time.Time) (IssueSummary, string, error) {
	var is IssueSummary
	var changed, first, last int64
	var top, catalog string
	if err := row.Scan(&is.IssueID, &is.ShortID, &is.Kind, &is.ErrorType, &is.Title, &is.Message, &is.State, &changed,
		&is.StepKind, &is.StepTechnical, &is.Screen, &top, &is.Symbolication, &first, &last, &is.FirstRelease, &is.Regressed,
		&catalog, &is.HTTPStatus); err != nil {
		return is, "", err
	}
	if catalog != "" {
		var m plain.Match
		if json.Unmarshal([]byte(catalog), &m) == nil {
			is.Catalog = &m
		}
	}
	is.StateChanged, is.FirstSeen, is.LastSeen = time.UnixMicro(changed).UTC(), time.UnixMicro(first).UTC(), time.UnixMicro(last).UTC()
	if top != "" {
		var f symbolicate.Frame
		if json.Unmarshal([]byte(top), &f) == nil {
			is.TopFrame = &f
		}
	}
	day := now.Add(-24 * time.Hour).UnixMicro()
	if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(ts_us >= ?), 0), COUNT(DISTINCT CASE WHEN ts_us >= ? AND session_id != '' THEN session_id END)
		FROM occurrences WHERE project_id = ? AND env = ? AND issue_id = ?`, day, day, project, env, is.IssueID).
		Scan(&is.Count, &is.Count24h, &is.Sessions24h); err != nil {
		return is, "", err
	}
	rows, err := s.r.QueryContext(ctx, `SELECT DISTINCT o.flow_id FROM occurrences o WHERE o.project_id = ? AND o.env = ? AND o.issue_id = ? AND o.flow_id != ''`,
		project, env, is.IssueID)
	if err != nil {
		return is, "", err
	}
	defer rows.Close()
	is.Flows = []string{}
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return is, "", err
		}
		is.Flows = append(is.Flows, f)
	}
	return is, is.IssueID, rows.Err()
}

// Issues lists issues, newest activity first. Issues whose every occurrence has been
// reprocessed away (the trace stopped failing) are hidden.
func (s *SQLite) Issues(ctx context.Context, project, env string, now time.Time) ([]IssueSummary, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT `+issueCols+` FROM issues WHERE project_id = ? AND env = ? ORDER BY last_seen DESC`, project, env)
	if err != nil {
		return nil, err
	}
	var list []IssueSummary
	// Scan rows fully before running per-issue queries on the same pool.
	var raw []IssueSummary
	for rows.Next() {
		var is IssueSummary
		var changed, first, last int64
		var top, catalog string
		if err := rows.Scan(&is.IssueID, &is.ShortID, &is.Kind, &is.ErrorType, &is.Title, &is.Message, &is.State, &changed,
			&is.StepKind, &is.StepTechnical, &is.Screen, &top, &is.Symbolication, &first, &last, &is.FirstRelease, &is.Regressed,
			&catalog, &is.HTTPStatus); err != nil {
			rows.Close()
			return nil, err
		}
		is.StateChanged, is.FirstSeen, is.LastSeen = time.UnixMicro(changed).UTC(), time.UnixMicro(first).UTC(), time.UnixMicro(last).UTC()
		if top != "" {
			var f symbolicate.Frame
			if json.Unmarshal([]byte(top), &f) == nil {
				is.TopFrame = &f
			}
		}
		raw = append(raw, is)
	}
	rows.Close()
	for _, is := range raw {
		full, err := s.Issue(ctx, project, env, is.ShortID, now, 0)
		if err != nil {
			return nil, err
		}
		if full.Count == 0 {
			continue
		}
		list = append(list, full.IssueSummary)
	}
	return list, nil
}

// Issue returns one issue by its short number with up to occLimit recent occurrences.
func (s *SQLite) Issue(ctx context.Context, project, env string, shortID int, now time.Time, occLimit int) (IssueDetail, error) {
	var d IssueDetail
	row := s.r.QueryRowContext(ctx, `SELECT `+issueCols+` FROM issues WHERE project_id = ? AND env = ? AND short_id = ?`, project, env, shortID)
	sum, id, err := s.scanIssue(ctx, row, project, env, now)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.IssueSummary = sum
	if occLimit <= 0 {
		return d, nil
	}
	var frames string
	if err := s.r.QueryRowContext(ctx, `SELECT frames FROM issues WHERE project_id = ? AND env = ? AND issue_id = ?`, project, env, id).Scan(&frames); err != nil {
		return d, err
	}
	_ = json.Unmarshal([]byte(frames), &d.Frames)

	rows, err := s.r.QueryContext(ctx, `SELECT trace_id, ts_us, flow_id, failed_seq, release_id, request_summary FROM occurrences
		WHERE project_id = ? AND env = ? AND issue_id = ? ORDER BY ts_us DESC LIMIT ?`, project, env, id, occLimit)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var o OccurrenceSummary
		var ts int64
		var req string
		if err := rows.Scan(&o.TraceID, &ts, &o.FlowID, &o.FailedSeq, &o.ReleaseID, &req); err != nil {
			rows.Close()
			return d, err
		}
		o.TS = time.UnixMicro(ts).UTC()
		_ = json.Unmarshal([]byte(req), &o.Request)
		d.Occurrences = append(d.Occurrences, o)
	}
	rows.Close()

	hr, err := s.r.QueryContext(ctx, `SELECT ts_us, from_state, to_state, reason FROM issue_states WHERE project_id = ? AND env = ? AND issue_id = ? ORDER BY ts_us`, project, env, id)
	if err != nil {
		return d, err
	}
	defer hr.Close()
	for hr.Next() {
		var c StateChange
		var ts int64
		if err := hr.Scan(&ts, &c.From, &c.To, &c.Reason); err != nil {
			return d, err
		}
		c.TS = time.UnixMicro(ts).UTC()
		d.History = append(d.History, c)
	}
	return d, hr.Err()
}
