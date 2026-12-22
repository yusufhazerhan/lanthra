package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, no CGO (F0.8)

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

// migrations are applied in order; their index+1 is the schema version (F1.14).
// Never edit an applied migration; append a new one.
// baseMigrations are versions 1-4; later ones live next to their code and are listed in order in
// migrations below (an explicit list, not init(): init order follows file names).
var baseMigrations = []string{
	`CREATE TABLE services (
		project_id  TEXT NOT NULL,
		env         TEXT NOT NULL,
		service     TEXT NOT NULL,
		stack       TEXT NOT NULL,
		sdk_name    TEXT NOT NULL DEFAULT '',
		sdk_version TEXT NOT NULL DEFAULT '',
		first_seen  INTEGER NOT NULL,
		last_seen   INTEGER NOT NULL,
		PRIMARY KEY (project_id, env, service)
	);
	CREATE TABLE spans (
		project_id     TEXT NOT NULL,
		env            TEXT NOT NULL,
		trace_id       TEXT NOT NULL,
		span_id        TEXT NOT NULL,
		parent_span_id TEXT NOT NULL DEFAULT '',
		service        TEXT NOT NULL,
		release_id     TEXT NOT NULL DEFAULT '',
		name           TEXT NOT NULL,
		kind           INTEGER NOT NULL,
		start_us       INTEGER NOT NULL,
		duration_us    INTEGER NOT NULL,
		status         INTEGER NOT NULL,
		status_message TEXT NOT NULL DEFAULT '',
		http_method    TEXT NOT NULL DEFAULT '',
		http_route     TEXT NOT NULL DEFAULT '',
		http_status    INTEGER NOT NULL DEFAULT 0,
		url_path       TEXT NOT NULL DEFAULT '',
		url_query      TEXT NOT NULL DEFAULT '',
		server_address TEXT NOT NULL DEFAULT '',
		db_system      TEXT NOT NULL DEFAULT '',
		db_namespace   TEXT NOT NULL DEFAULT '',
		db_collection  TEXT NOT NULL DEFAULT '',
		db_operation   TEXT NOT NULL DEFAULT '',
		db_query       TEXT NOT NULL DEFAULT '',
		db_query_hash  TEXT NOT NULL DEFAULT '',
		attrs          TEXT NOT NULL DEFAULT '{}',
		ingested_us    INTEGER NOT NULL,
		PRIMARY KEY (trace_id, span_id)
	) WITHOUT ROWID;
	CREATE INDEX spans_scope_start ON spans(project_id, env, start_us);
	CREATE INDEX spans_server_start ON spans(project_id, env, start_us) WHERE parent_span_id = '' OR kind = 2;
	CREATE INDEX spans_query_hash ON spans(db_query_hash, start_us) WHERE db_query_hash != '';
	CREATE TABLE exceptions (
		exception_id   TEXT PRIMARY KEY,
		project_id     TEXT NOT NULL,
		env            TEXT NOT NULL,
		service        TEXT NOT NULL,
		ts_us          INTEGER NOT NULL,
		trace_id       TEXT NOT NULL DEFAULT '',
		span_id        TEXT NOT NULL DEFAULT '',
		source         TEXT NOT NULL,
		type           TEXT NOT NULL DEFAULT '',
		message        TEXT NOT NULL DEFAULT '',
		stacktrace_raw TEXT NOT NULL DEFAULT '',
		handled        INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX exceptions_trace ON exceptions(trace_id);
	CREATE INDEX exceptions_scope_ts ON exceptions(project_id, env, ts_us);`,

	// 2: flows (F3). Shape steps are stored as JSON on the shape row instead of a separate
	// flow_steps table (docs/05 §4.2); one shape's steps are always read together.
	`CREATE TABLE flows (
		project_id   TEXT NOT NULL,
		env          TEXT NOT NULL,
		flow_id      TEXT NOT NULL,
		trigger_kind TEXT NOT NULL,
		trigger_key  TEXT NOT NULL,
		screen_route TEXT NOT NULL DEFAULT '',
		action_label TEXT NOT NULL DEFAULT '',
		name         TEXT NOT NULL,
		first_seen   INTEGER NOT NULL,
		last_seen    INTEGER NOT NULL,
		PRIMARY KEY (project_id, env, flow_id)
	);
	CREATE TABLE flow_shapes (
		project_id TEXT NOT NULL,
		env        TEXT NOT NULL,
		flow_id    TEXT NOT NULL,
		shape_id   TEXT NOT NULL,
		first_seen INTEGER NOT NULL,
		last_seen  INTEGER NOT NULL,
		steps      TEXT NOT NULL,
		PRIMARY KEY (project_id, env, flow_id, shape_id)
	);
	CREATE TABLE steps (
		project_id     TEXT NOT NULL,
		env            TEXT NOT NULL,
		step_key       TEXT NOT NULL,
		step_kind      TEXT NOT NULL,
		service        TEXT NOT NULL,
		technical_name TEXT NOT NULL,
		first_seen     INTEGER NOT NULL,
		last_seen      INTEGER NOT NULL,
		PRIMARY KEY (project_id, env, step_key)
	);
	CREATE TABLE flow_runs (
		project_id     TEXT NOT NULL,
		env            TEXT NOT NULL,
		trace_id       TEXT NOT NULL,
		flow_id        TEXT NOT NULL,
		shape_id       TEXT NOT NULL,
		ts_us          INTEGER NOT NULL,
		duration_us    INTEGER NOT NULL,
		outcome        TEXT NOT NULL,
		failed_seq     INTEGER NOT NULL,
		release_id     TEXT NOT NULL DEFAULT '',
		session_id     TEXT NOT NULL DEFAULT '',
		step_durations TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (project_id, env, trace_id)
	);
	CREATE INDEX flow_runs_flow_ts ON flow_runs(project_id, env, flow_id, ts_us);
	CREATE INDEX spans_ingested ON spans(ingested_us);`,

	// 3: issues (F5) and service roots for source-map lookup.
	`ALTER TABLE services ADD COLUMN app_root TEXT NOT NULL DEFAULT '';
	ALTER TABLE services ADD COLUMN repo_root TEXT NOT NULL DEFAULT '';
	CREATE TABLE issues (
		project_id      TEXT NOT NULL,
		env             TEXT NOT NULL,
		issue_id        TEXT NOT NULL,
		short_id        INTEGER NOT NULL,
		kind            TEXT NOT NULL,
		error_type      TEXT NOT NULL DEFAULT '',
		title_technical TEXT NOT NULL,
		message         TEXT NOT NULL DEFAULT '',
		state           TEXT NOT NULL,
		state_changed   INTEGER NOT NULL,
		step_key        TEXT NOT NULL DEFAULT '',
		step_kind       TEXT NOT NULL DEFAULT '',
		step_technical  TEXT NOT NULL DEFAULT '',
		screen_route    TEXT NOT NULL DEFAULT '',
		top_frame       TEXT NOT NULL DEFAULT '',
		frames          TEXT NOT NULL DEFAULT '[]',
		symbolication   TEXT NOT NULL DEFAULT '',
		first_seen      INTEGER NOT NULL,
		last_seen       INTEGER NOT NULL,
		first_release   TEXT NOT NULL DEFAULT '',
		regressed_count INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (project_id, env, issue_id)
	);
	CREATE UNIQUE INDEX issues_short ON issues(project_id, env, short_id);
	CREATE TABLE occurrences (
		project_id      TEXT NOT NULL,
		env             TEXT NOT NULL,
		trace_id        TEXT NOT NULL,
		issue_id        TEXT NOT NULL,
		ts_us           INTEGER NOT NULL,
		flow_id         TEXT NOT NULL DEFAULT '',
		failed_seq      INTEGER NOT NULL DEFAULT -1,
		release_id      TEXT NOT NULL DEFAULT '',
		session_id      TEXT NOT NULL DEFAULT '',
		exception_id    TEXT NOT NULL DEFAULT '',
		request_summary TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (project_id, env, trace_id)
	);
	CREATE INDEX occurrences_issue_ts ON occurrences(project_id, env, issue_id, ts_us);
	CREATE TABLE issue_states (
		project_id TEXT NOT NULL,
		env        TEXT NOT NULL,
		issue_id   TEXT NOT NULL,
		ts_us      INTEGER NOT NULL,
		from_state TEXT NOT NULL,
		to_state   TEXT NOT NULL,
		reason     TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX issue_states_issue ON issue_states(project_id, env, issue_id, ts_us);`,

	// 4: plain-language catalog match (F6) and the failing step's status.
	`ALTER TABLE issues ADD COLUMN catalog TEXT NOT NULL DEFAULT '';
	ALTER TABLE issues ADD COLUMN http_status INTEGER NOT NULL DEFAULT 0;`,
}

// migrations is every schema version in order: index 0 is version 1.
var migrations = append(baseMigrations[:len(baseMigrations):len(baseMigrations)],
	dispatchMigration, // 5
	authMigration,     // 6
	samplingMigration, // 7
	// 8: build path to repo path map of a containerised app (docs/07 §6.1).
	`ALTER TABLE services ADD COLUMN path_map TEXT NOT NULL DEFAULT '';`,
	workspaceMigration, // 9: workspaces and alerts
)

// SQLite is the local store.
type SQLite struct {
	path   string
	w      *sql.DB // single writer connection
	r      *sql.DB // reader pool
	mu     sync.Mutex
	lastWr time.Time

	onChange atomic.Pointer[func(IssueChange)]

	// Live: this store serves a live server (server mode). A fix then counts only once it is
	// deployed: evidence comes from runs of a release newer than the one live at the fix
	// (docs/12 §11, §13.6). Set before the engine starts.
	Live bool
}

// OpenSQLite opens (and migrates) the database at dir/lanthra.db.
func OpenSQLite(ctx context.Context, dir string) (*SQLite, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "lanthra.db")
	w, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=auto_vacuum(INCREMENTAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	s := &SQLite{path: path, w: w}
	if err := s.migrate(ctx); err != nil {
		w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(4)
	s.r = r
	return s, nil
}

func (s *SQLite) migrate(ctx context.Context) error {
	if _, err := s.w.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_us INTEGER NOT NULL)`); err != nil {
		return err
	}
	var cur int
	if err := s.w.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&cur); err != nil {
		return err
	}
	if cur > len(migrations) {
		return fmt.Errorf("veritabanı şeması (%d) bu sürümden yeni (%d); Lanthra'yı güncelle", cur, len(migrations))
	}
	if cur > 0 && cur < len(migrations) {
		// Upgrade (F12.21): keep a copy of the old schema's data first, so a failed or unwanted
		// upgrade can go back by putting this file in place of lanthra.db with the old version.
		if err := s.preUpgradeCopy(ctx, cur); err != nil {
			return fmt.Errorf("yükseltme öncesi yedek alınamadı: %w", err)
		}
	}
	for v := cur + 1; v <= len(migrations); v++ {
		tx, err := s.w.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[v-1]); err != nil {
			tx.Rollback()
			return fmt.Errorf("göç %d: %w", v, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (?, ?)`, v, time.Now().UnixMicro()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion returns the applied schema version.
func (s *SQLite) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.w.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}

// Write stores a batch in one transaction. Re-sent spans (exporter retries) are ignored.
func (s *SQLite) Write(ctx context.Context, b model.Batch) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, sv := range b.Services {
		_, err := tx.ExecContext(ctx, `INSERT INTO services (project_id, env, service, stack, sdk_name, sdk_version, first_seen, last_seen, app_root, repo_root, path_map)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT (project_id, env, service) DO UPDATE SET
				last_seen = excluded.last_seen, stack = excluded.stack,
				sdk_name = excluded.sdk_name, sdk_version = excluded.sdk_version,
				app_root = CASE WHEN excluded.app_root != '' THEN excluded.app_root ELSE app_root END,
				repo_root = CASE WHEN excluded.repo_root != '' THEN excluded.repo_root ELSE repo_root END,
				path_map = CASE WHEN excluded.path_map != '' THEN excluded.path_map ELSE path_map END`,
			sv.ProjectID, sv.Env, sv.Service, sv.Stack, sv.SDKName, sv.SDKVersion,
			sv.LastSeen.UnixMicro(), sv.LastSeen.UnixMicro(), sv.AppRoot, sv.RepoRoot, sv.PathMap)
		if err != nil {
			return fmt.Errorf("services: %w", err)
		}
	}

	if len(b.Spans) > 0 {
		st, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO spans VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, sp := range b.Spans {
			attrs, _ := json.Marshal(sp.Attrs)
			if _, err := st.ExecContext(ctx,
				sp.ProjectID, sp.Env, sp.TraceID, sp.SpanID, sp.ParentSpanID, sp.Service, sp.ReleaseID,
				sp.Name, sp.Kind, sp.Start.UnixMicro(), sp.DurationUS, sp.Status, sp.StatusMessage,
				sp.HTTPMethod, sp.HTTPRoute, sp.HTTPStatus, sp.URLPath, sp.URLQuery, sp.ServerAddress,
				sp.DBSystem, sp.DBNamespace, sp.DBCollection, sp.DBOperation, sp.DBQuery, sp.DBQueryHash,
				string(attrs), sp.IngestedAt.UnixMicro()); err != nil {
				return fmt.Errorf("spans: %w", err)
			}
		}
	}

	if len(b.Exceptions) > 0 {
		st, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO exceptions VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, e := range b.Exceptions {
			if _, err := st.ExecContext(ctx, e.ExceptionID, e.ProjectID, e.Env, e.Service, e.TS.UnixMicro(),
				e.TraceID, e.SpanID, e.Source, e.Type, e.Message, e.StacktraceRaw, boolInt(e.Handled)); err != nil {
				return fmt.Errorf("exceptions: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	s.lastWr = time.Now()
	s.mu.Unlock()
	return nil
}

// RecentTraces lists the newest traces by their root span (or server span when the root
// came from a browser we did not receive).
func (s *SQLite) RecentTraces(ctx context.Context, project, env string, limit int) ([]TraceSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := s.r.QueryContext(ctx, `
		WITH roots AS (
			SELECT trace_id, service, name, http_route, http_method, http_status, start_us, duration_us,
			       ROW_NUMBER() OVER (PARTITION BY trace_id ORDER BY (parent_span_id = '') DESC, (kind = 2) DESC, start_us) AS rn
			FROM spans
			WHERE project_id = ? AND env = ? AND (parent_span_id = '' OR kind = 2)
		)
		SELECT r.trace_id, r.service, r.name, r.http_route, r.http_method, r.http_status, r.start_us, r.duration_us,
		       (SELECT COUNT(*) FROM spans x WHERE x.trace_id = r.trace_id),
		       EXISTS (SELECT 1 FROM spans x WHERE x.trace_id = r.trace_id AND x.status = 2)
		         OR EXISTS (SELECT 1 FROM exceptions e WHERE e.trace_id = r.trace_id)
		FROM roots r WHERE r.rn = 1
		ORDER BY r.start_us DESC LIMIT ?`, project, env, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TraceSummary
	for rows.Next() {
		var t TraceSummary
		var startUS int64
		if err := rows.Scan(&t.TraceID, &t.Service, &t.Root, &t.Route, &t.Method, &t.HTTPStatus, &startUS,
			&t.DurationUS, &t.SpanCount, &t.HasError); err != nil {
			return nil, err
		}
		t.Start = time.UnixMicro(startUS).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

// Trace returns every span and exception of one trace, ordered by start time.
func (s *SQLite) Trace(ctx context.Context, traceID string) ([]model.Span, []model.Exception, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT project_id, env, trace_id, span_id, parent_span_id, service, release_id,
		name, kind, start_us, duration_us, status, status_message, http_method, http_route, http_status,
		url_path, url_query, server_address, db_system, db_namespace, db_collection, db_operation, db_query,
		db_query_hash, attrs, ingested_us FROM spans WHERE trace_id = ? ORDER BY start_us`, traceID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var spans []model.Span
	for rows.Next() {
		var sp model.Span
		var startUS, ingUS int64
		var attrs string
		if err := rows.Scan(&sp.ProjectID, &sp.Env, &sp.TraceID, &sp.SpanID, &sp.ParentSpanID, &sp.Service,
			&sp.ReleaseID, &sp.Name, &sp.Kind, &startUS, &sp.DurationUS, &sp.Status, &sp.StatusMessage,
			&sp.HTTPMethod, &sp.HTTPRoute, &sp.HTTPStatus, &sp.URLPath, &sp.URLQuery, &sp.ServerAddress,
			&sp.DBSystem, &sp.DBNamespace, &sp.DBCollection, &sp.DBOperation, &sp.DBQuery, &sp.DBQueryHash,
			&attrs, &ingUS); err != nil {
			return nil, nil, err
		}
		sp.Start = time.UnixMicro(startUS).UTC()
		sp.IngestedAt = time.UnixMicro(ingUS).UTC()
		_ = json.Unmarshal([]byte(attrs), &sp.Attrs)
		spans = append(spans, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	erows, err := s.r.QueryContext(ctx, `SELECT exception_id, project_id, env, service, ts_us, trace_id, span_id,
		source, type, message, stacktrace_raw, handled FROM exceptions WHERE trace_id = ? ORDER BY ts_us`, traceID)
	if err != nil {
		return nil, nil, err
	}
	defer erows.Close()
	var exs []model.Exception
	for erows.Next() {
		var e model.Exception
		var tsUS int64
		var handled int
		if err := erows.Scan(&e.ExceptionID, &e.ProjectID, &e.Env, &e.Service, &tsUS, &e.TraceID, &e.SpanID,
			&e.Source, &e.Type, &e.Message, &e.StacktraceRaw, &handled); err != nil {
			return nil, nil, err
		}
		e.TS = time.UnixMicro(tsUS).UTC()
		e.Handled = handled == 1
		exs = append(exs, e)
	}
	return spans, exs, erows.Err()
}

// DeleteBefore removes raw records older than t and reclaims disk space (F1.17).
func (s *SQLite) DeleteBefore(ctx context.Context, t time.Time) (int64, error) {
	return s.deleteBefore(ctx, "", t)
}

// DeleteProjectBefore removes one project's raw records older than t, in every environment: a
// project may keep its data for less time than the server's window (limits set by a program that embeds the server, docs/04 §15).
func (s *SQLite) DeleteProjectBefore(ctx context.Context, project string, t time.Time) (int64, error) {
	if project == "" {
		return 0, errors.New("proje boş")
	}
	return s.deleteBefore(ctx, project, t)
}

// deleteBefore deletes raw records older than t, of one project or ("") of all.
func (s *SQLite) deleteBefore(ctx context.Context, project string, t time.Time) (int64, error) {
	us := t.UnixMicro()
	where := func(ts string) (string, []any) {
		if project == "" {
			return ts + ` < ?`, []any{us}
		}
		return ts + ` < ? AND project_id = ?`, []any{us, project}
	}
	q, args := where("start_us")
	res, err := s.w.ExecContext(ctx, `DELETE FROM spans WHERE `+q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	// Runs are raw-derived; flows, shapes and the step dictionary stay (names live on them).
	// Occurrences go with their traces; issues stay (their number and state are the user's).
	for _, table := range []string{"exceptions", "flow_runs", "occurrences", "dropped_traces"} {
		q, args := where("ts_us")
		if _, err := s.w.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+q, args...); err != nil {
			return n, err
		}
	}
	_, err = s.w.ExecContext(ctx, `PRAGMA incremental_vacuum; PRAGMA wal_checkpoint(TRUNCATE);`)
	return n, err
}

// SessionsBetween counts the distinct sessions a project's runs came from in [from, to), in
// every environment (a usage meter for programs that embed the server).
func (s *SQLite) SessionsBetween(ctx context.Context, project string, from, to time.Time) (int, error) {
	var n int
	err := s.r.QueryRowContext(ctx, `SELECT COUNT(DISTINCT session_id) FROM flow_runs
		WHERE project_id = ? AND ts_us >= ? AND ts_us < ? AND session_id <> ''`, project, from.UnixMicro(), to.UnixMicro()).Scan(&n)
	return n, err
}

// Stats reports counts, last write time and file size.
func (s *SQLite) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	if err := s.r.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM spans), (SELECT COUNT(*) FROM exceptions)`).
		Scan(&st.Spans, &st.Exceptions); err != nil {
		return st, err
	}
	s.mu.Lock()
	st.LastWrite = s.lastWr
	s.mu.Unlock()
	for _, ext := range []string{"", "-wal"} {
		if fi, err := os.Stat(s.path + ext); err == nil {
			st.SizeBytes += fi.Size()
		}
	}
	return st, nil
}

// Close closes both connections.
func (s *SQLite) Close() error {
	err := s.r.Close()
	if err2 := s.w.Close(); err == nil {
		err = err2
	}
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
