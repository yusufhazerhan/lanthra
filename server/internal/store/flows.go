package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
)

// FlowSummary is one row of the flow list (F3.13).
type FlowSummary struct {
	FlowID      string    `json:"flow_id"`
	Name        string    `json:"name"`
	TriggerKind string    `json:"trigger_kind"`
	Screen      string    `json:"screen,omitempty"`
	ActionLabel string    `json:"action_label,omitempty"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Runs24h     int       `json:"runs_24h"`
	Errors24h   int       `json:"errors_24h"`
	// Estimated: the app samples traces (head sampling), so counts are scaled up from a sample.
	Estimated   bool   `json:"estimated,omitempty"`
	LastOutcome string `json:"last_outcome"`
	LastDurUS   int64  `json:"last_duration_us"`
	// Speed over the last 24 h (F8.1, F8.4; docs/08 §2): percentiles of the whole action and a
	// class: hizli (≤ 1 s p75), kabul (≤ 3 s), yavas, az_ornek (too few runs to say).
	P50US     int64        `json:"p50_us"`
	P75US     int64        `json:"p75_us"`
	P95US     int64        `json:"p95_us"`
	Speed     string       `json:"speed"`
	State     string       `json:"state"` // saglikli, hatali, sessiz
	Steps     []flows.Step `json:"steps"` // primary shape
	PlainName *plain.Name  `json:"plain_name,omitempty"`
}

// ShapeDetail is one variant of a flow (F3.6).
type ShapeDetail struct {
	ShapeID     string       `json:"shape_id"`
	FirstSeen   time.Time    `json:"first_seen"`
	LastSeen    time.Time    `json:"last_seen"`
	Runs        int          `json:"runs"`
	Errors      int          `json:"errors"`
	EndsInError bool         `json:"ends_in_error"`
	Primary     bool         `json:"primary"`
	Steps       []flows.Step `json:"steps"`
}

// RunSummary is one execution of a flow.
type RunSummary struct {
	TraceID       string           `json:"trace_id"`
	ShapeID       string           `json:"shape_id"`
	TS            time.Time        `json:"ts"`
	DurationUS    int64            `json:"duration_us"`
	Outcome       string           `json:"outcome"`
	FailedSeq     int              `json:"failed_seq"`
	StepDurations map[string]int64 `json:"step_durations"`
	// SampledOut: tail sampling kept only this summary; the raw trace is gone.
	SampledOut bool `json:"sampled_out,omitempty"`
}

// FlowDetail is a flow with its shapes and recent runs.
type FlowDetail struct {
	FlowSummary
	Shapes []ShapeDetail `json:"shapes"`
	Runs   []RunSummary  `json:"runs"`
}

// ErrNotFound is returned when a flow does not exist.
var ErrNotFound = errors.New("bulunamadı")

// TracesIngestedBetween lists traces that received spans in (after, before], oldest first,
// plus the newest ingest time among them (the engine's next watermark).
// Cursor is a position in ingestion order: (time, trace id). Pages continue after it, so any
// number of traces written in the same microsecond (one large batch) are all seen (F13.10).
type Cursor struct {
	US    int64
	Trace string
}

func (s *SQLite) TracesIngestedBetween(ctx context.Context, after Cursor, beforeUS int64, limit int) ([]string, Cursor, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT trace_id, MAX(ingested_us) m FROM spans
		WHERE ingested_us >= ? AND ingested_us <= ? GROUP BY trace_id
		HAVING m > ? OR (m = ? AND trace_id > ?)
		ORDER BY m, trace_id LIMIT ?`, after.US, beforeUS, after.US, after.US, after.Trace, limit)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	var ids []string
	next := after
	for rows.Next() {
		var id string
		var m int64
		if err := rows.Scan(&id, &m); err != nil {
			return nil, after, err
		}
		ids = append(ids, id)
		next = Cursor{US: m, Trace: id}
	}
	return ids, next, rows.Err()
}

// SaveFlowRun records one run. A trace maps to exactly one run: when late spans change a
// trace's trigger (e.g. the browser action arrives after the server spans), the old run is
// replaced, so re-processing is always safe.
func (s *SQLite) SaveFlowRun(ctx context.Context, r flows.Run) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := r.Start.UnixMicro()

	if _, err := tx.ExecContext(ctx, `DELETE FROM flow_runs WHERE project_id = ? AND env = ? AND trace_id = ?`,
		r.ProjectID, r.Env, r.TraceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO flows VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (project_id, env, flow_id) DO UPDATE SET
			first_seen = MIN(first_seen, excluded.first_seen),
			last_seen = MAX(last_seen, excluded.last_seen),
			action_label = CASE WHEN excluded.last_seen >= last_seen THEN excluded.action_label ELSE action_label END,
			name = CASE WHEN excluded.last_seen >= last_seen THEN excluded.name ELSE name END`,
		r.ProjectID, r.Env, r.FlowID, r.TriggerKind, r.TriggerKey, r.Screen, r.ActionLabel, r.Name, ts, ts); err != nil {
		return err
	}
	stepsJSON, _ := json.Marshal(r.Steps)
	if _, err := tx.ExecContext(ctx, `INSERT INTO flow_shapes VALUES (?,?,?,?,?,?,?)
		ON CONFLICT (project_id, env, flow_id, shape_id) DO UPDATE SET
			first_seen = MIN(first_seen, excluded.first_seen),
			last_seen = MAX(last_seen, excluded.last_seen),
			steps = CASE WHEN excluded.last_seen >= last_seen THEN excluded.steps ELSE steps END`,
		r.ProjectID, r.Env, r.FlowID, r.ShapeID, ts, ts, string(stepsJSON)); err != nil {
		return err
	}
	for _, st := range r.Steps {
		if _, err := tx.ExecContext(ctx, `INSERT INTO steps VALUES (?,?,?,?,?,?,?,?)
			ON CONFLICT (project_id, env, step_key) DO UPDATE SET
				first_seen = MIN(first_seen, excluded.first_seen), last_seen = MAX(last_seen, excluded.last_seen)`,
			r.ProjectID, r.Env, st.Key, st.Kind, st.Service, st.Technical, ts, ts); err != nil {
			return err
		}
	}
	durs := make(map[string]int64, len(r.Steps))
	for _, st := range r.Steps {
		durs[strconv.Itoa(st.Seq)] = st.DurationUS
	}
	dursJSON, _ := json.Marshal(durs)
	if _, err := tx.ExecContext(ctx, `INSERT INTO flow_runs (project_id, env, trace_id, flow_id, shape_id, ts_us, duration_us, outcome,
		failed_seq, release_id, session_id, step_durations, weight) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ProjectID, r.Env, r.TraceID, r.FlowID, r.ShapeID, ts, r.DurationUS, r.Outcome, r.FailedSeq,
		r.ReleaseID, r.SessionID, string(dursJSON), r.Weight); err != nil {
		return err
	}
	return tx.Commit()
}

// Flows lists a project's flows with 24 h counters and the primary shape's steps.
func (s *SQLite) Flows(ctx context.Context, project, env string, now time.Time) ([]FlowSummary, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT flow_id FROM flows WHERE project_id = ? AND env = ? ORDER BY last_seen DESC`, project, env)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := make([]FlowSummary, 0, len(ids))
	for _, id := range ids {
		d, err := s.flow(ctx, project, env, id, now, 0)
		if err != nil {
			return nil, err
		}
		out = append(out, d.FlowSummary)
	}
	return out, nil
}

// Flow returns one flow with shapes and the most recent runs.
func (s *SQLite) Flow(ctx context.Context, project, env, flowID string, now time.Time) (FlowDetail, error) {
	return s.flow(ctx, project, env, flowID, now, 30)
}

func (s *SQLite) flow(ctx context.Context, project, env, flowID string, now time.Time, runLimit int) (FlowDetail, error) {
	var d FlowDetail
	var first, last int64
	err := s.r.QueryRowContext(ctx, `SELECT flow_id, name, trigger_kind, screen_route, action_label, first_seen, last_seen
		FROM flows WHERE project_id = ? AND env = ? AND flow_id = ?`, project, env, flowID).
		Scan(&d.FlowID, &d.Name, &d.TriggerKind, &d.Screen, &d.ActionLabel, &first, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.FirstSeen, d.LastSeen = time.UnixMicro(first).UTC(), time.UnixMicro(last).UTC()
	day := now.Add(-24 * time.Hour).UnixMicro()

	if err := s.r.QueryRowContext(ctx, `SELECT CAST(ROUND(COALESCE(SUM(weight), 0)) AS INTEGER),
		CAST(ROUND(COALESCE(SUM((outcome = 'hata') * weight), 0)) AS INTEGER), COALESCE(MAX(weight), 1) > 1
		FROM flow_runs WHERE project_id = ? AND env = ? AND flow_id = ? AND ts_us >= ?`, project, env, flowID, day).
		Scan(&d.Runs24h, &d.Errors24h, &d.Estimated); err != nil {
		return d, err
	}
	if err := s.speed(ctx, &d.FlowSummary, project, env, flowID, day); err != nil {
		return d, err
	}
	_ = s.r.QueryRowContext(ctx, `SELECT outcome, duration_us FROM flow_runs
		WHERE project_id = ? AND env = ? AND flow_id = ? ORDER BY ts_us DESC LIMIT 1`, project, env, flowID).
		Scan(&d.LastOutcome, &d.LastDurUS)

	// Shapes with run counts (all time and last 24 h, for picking the primary one).
	rows, err := s.r.QueryContext(ctx, `SELECT sh.shape_id, sh.first_seen, sh.last_seen, sh.steps,
			(SELECT CAST(ROUND(COALESCE(SUM(weight), 0)) AS INTEGER) FROM flow_runs r WHERE r.project_id = sh.project_id AND r.env = sh.env AND r.flow_id = sh.flow_id AND r.shape_id = sh.shape_id),
			(SELECT CAST(ROUND(COALESCE(SUM(weight), 0)) AS INTEGER) FROM flow_runs r WHERE r.project_id = sh.project_id AND r.env = sh.env AND r.flow_id = sh.flow_id AND r.shape_id = sh.shape_id AND r.outcome = 'hata'),
			(SELECT COUNT(*) FROM flow_runs r WHERE r.project_id = sh.project_id AND r.env = sh.env AND r.flow_id = sh.flow_id AND r.shape_id = sh.shape_id AND r.ts_us >= ?)
		FROM flow_shapes sh WHERE sh.project_id = ? AND sh.env = ? AND sh.flow_id = ?`, day, project, env, flowID)
	if err != nil {
		return d, err
	}
	type cand struct {
		ShapeDetail
		recent int
	}
	var shapes []cand
	for rows.Next() {
		var c cand
		var f, l int64
		var steps string
		if err := rows.Scan(&c.ShapeID, &f, &l, &steps, &c.Runs, &c.Errors, &c.recent); err != nil {
			rows.Close()
			return d, err
		}
		c.FirstSeen, c.LastSeen = time.UnixMicro(f).UTC(), time.UnixMicro(l).UTC()
		_ = json.Unmarshal([]byte(steps), &c.Steps)
		c.EndsInError = c.Runs > 0 && c.Errors == c.Runs
		if c.Runs > 0 { // shapes left without runs (trace re-classified) are dropped from view
			shapes = append(shapes, c)
		}
	}
	rows.Close()
	sort.SliceStable(shapes, func(i, j int) bool {
		if shapes[i].recent != shapes[j].recent {
			return shapes[i].recent > shapes[j].recent
		}
		return shapes[i].LastSeen.After(shapes[j].LastSeen)
	})
	for i, c := range shapes {
		c.Primary = i == 0
		d.Shapes = append(d.Shapes, c.ShapeDetail)
	}
	if len(d.Shapes) > 0 {
		d.Steps = d.Shapes[0].Steps
	}
	var firstKind, firstTech string
	if len(d.Steps) > 0 {
		firstKind, firstTech = d.Steps[0].Kind, d.Steps[0].Technical
	}
	n := plain.FlowName(d.TriggerKind, d.ActionLabel, d.Screen, firstKind, firstTech)
	d.PlainName = &n

	switch {
	case now.Sub(d.LastSeen) > 7*24*time.Hour:
		d.State = "sessiz"
	case d.LastOutcome == "hata":
		d.State = "hatali"
	default:
		d.State = "saglikli"
	}

	if runLimit > 0 {
		rr, err := s.r.QueryContext(ctx, `SELECT r.trace_id, r.shape_id, r.ts_us, r.duration_us, r.outcome, r.failed_seq, r.step_durations,
				EXISTS (SELECT 1 FROM dropped_traces d WHERE d.project_id = r.project_id AND d.env = r.env AND d.trace_id = r.trace_id)
			FROM flow_runs r WHERE r.project_id = ? AND r.env = ? AND r.flow_id = ? ORDER BY r.ts_us DESC LIMIT ?`, project, env, flowID, runLimit)
		if err != nil {
			return d, err
		}
		defer rr.Close()
		for rr.Next() {
			var r RunSummary
			var ts int64
			var durs string
			if err := rr.Scan(&r.TraceID, &r.ShapeID, &ts, &r.DurationUS, &r.Outcome, &r.FailedSeq, &durs, &r.SampledOut); err != nil {
				return d, err
			}
			r.TS = time.UnixMicro(ts).UTC()
			_ = json.Unmarshal([]byte(durs), &r.StepDurations)
			d.Runs = append(d.Runs, r)
		}
		if err := rr.Err(); err != nil {
			return d, err
		}
	}
	return d, nil
}

// speed fills a flow's percentiles and class from its runs since day (docs/08 §2.2–2.3). Runs are
// unweighted here: head sampling keeps a random share, so the shape of the distribution holds.
func (s *SQLite) speed(ctx context.Context, f *FlowSummary, project, env, flowID string, day int64) error {
	where := ` FROM flow_runs WHERE project_id = ? AND env = ? AND flow_id = ? AND ts_us >= ?`
	var n int
	if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*)`+where, project, env, flowID, day).Scan(&n); err != nil {
		return err
	}
	at := func(p int) int64 {
		var v int64
		if n > 0 {
			_ = s.r.QueryRowContext(ctx, `SELECT duration_us`+where+` ORDER BY duration_us LIMIT 1 OFFSET ?`,
				project, env, flowID, day, min(n-1, n*p/100)).Scan(&v)
		}
		return v
	}
	f.P50US, f.P75US, f.P95US = at(50), at(75), at(95)
	minRuns := 50
	if env == "yerel" {
		minRuns = 5
	}
	switch {
	case n < minRuns:
		f.Speed = "az_ornek"
	case f.P75US <= 1_000_000:
		f.Speed = "hizli"
	case f.P75US <= 3_000_000:
		f.Speed = "kabul"
	default:
		f.Speed = "yavas"
	}
	return nil
}
