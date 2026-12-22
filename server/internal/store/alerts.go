package store

// Alert settings, web hooks and the record of what was sent. Every query is scoped by workspace;
// workspace 0 stands for the projects that are in no workspace.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// AlertSettings are one workspace's alert rules.
type AlertSettings struct {
	RepeatMinutes int    `json:"repeat_minutes"` // at most one alert per issue, kind and target in this window
	QuietStart    int    `json:"quiet_start"`    // minutes after midnight, -1: none
	QuietEnd      int    `json:"quiet_end"`
	TZ            string `json:"tz"`
	Lang          string `json:"lang"` // en or tr
}

// AlertChannel is a web hook alerts go to. Its address and secret never leave the server.
type AlertChannel struct {
	ID     int64
	Kind   string // webhook, slack, discord
	URL    string
	Secret string
	Kinds  []string
}

// AlertLogEntry is one alert decision.
type AlertLogEntry struct {
	Project string    `json:"project"`
	Env     string    `json:"env"`
	Issue   int       `json:"issue"`
	Kind    string    `json:"kind"`
	Target  string    `json:"target"`
	Outcome string    `json:"outcome"`
	Detail  string    `json:"detail,omitempty"`
	At      time.Time `json:"at"`
}

// AlertSettings returns a workspace's rules; ok=false until someone saves them.
func (s *SQLite) AlertSettings(ctx context.Context, ws int64) (a AlertSettings, ok bool, err error) {
	err = s.r.QueryRowContext(ctx, `SELECT repeat_minutes, quiet_start, quiet_end, tz, lang FROM alert_settings WHERE workspace_id = ?`, ws).
		Scan(&a.RepeatMinutes, &a.QuietStart, &a.QuietEnd, &a.TZ, &a.Lang)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

// SaveAlertSettings stores a workspace's rules.
func (s *SQLite) SaveAlertSettings(ctx context.Context, ws int64, a AlertSettings) error {
	_, err := s.w.ExecContext(ctx, `INSERT INTO alert_settings (workspace_id, repeat_minutes, quiet_start, quiet_end, tz, lang)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id) DO UPDATE SET repeat_minutes = excluded.repeat_minutes,
		quiet_start = excluded.quiet_start, quiet_end = excluded.quiet_end, tz = excluded.tz, lang = excluded.lang`,
		ws, a.RepeatMinutes, a.QuietStart, a.QuietEnd, a.TZ, a.Lang)
	return err
}

// AddAlertChannel stores a web hook and returns its id.
func (s *SQLite) AddAlertChannel(ctx context.Context, ws int64, c AlertChannel) (int64, error) {
	res, err := s.w.ExecContext(ctx, `INSERT INTO alert_channels (workspace_id, kind, url, secret, kinds, created_us) VALUES (?, ?, ?, ?, ?, ?)`,
		ws, c.Kind, c.URL, c.Secret, strings.Join(c.Kinds, ","), time.Now().UnixMicro())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// AlertChannels lists a workspace's web hooks.
func (s *SQLite) AlertChannels(ctx context.Context, ws int64) ([]AlertChannel, error) {
	out := []AlertChannel{}
	err := s.each(ctx, `SELECT id, kind, url, secret, kinds FROM alert_channels WHERE workspace_id = ? ORDER BY id`, func(scan func(...any) error) error {
		var c AlertChannel
		var kinds string
		if err := scan(&c.ID, &c.Kind, &c.URL, &c.Secret, &kinds); err != nil {
			return err
		}
		c.Kinds = splitList(kinds)
		out = append(out, c)
		return nil
	}, ws)
	return out, err
}

// DeleteAlertChannel removes a web hook of the workspace.
func (s *SQLite) DeleteAlertChannel(ctx context.Context, ws, id int64) error {
	return s.deleteOne(ctx, `DELETE FROM alert_channels WHERE workspace_id = ? AND id = ?`, ws, id)
}

// AlertPref is what a person wants by e-mail; ok=false until they choose.
func (s *SQLite) AlertPref(ctx context.Context, ws int64, email string) (kinds []string, ok bool, err error) {
	var list string
	err = s.r.QueryRowContext(ctx, `SELECT kinds FROM alert_prefs WHERE workspace_id = ? AND email = ?`, ws, normEmail(email)).Scan(&list)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return splitList(list), err == nil, err
}

// SetAlertPref stores what a person wants by e-mail (empty: nothing).
func (s *SQLite) SetAlertPref(ctx context.Context, ws int64, email string, kinds []string) error {
	_, err := s.w.ExecContext(ctx, `INSERT INTO alert_prefs (workspace_id, email, kinds) VALUES (?, ?, ?)
		ON CONFLICT (workspace_id, email) DO UPDATE SET kinds = excluded.kinds`, ws, normEmail(email), strings.Join(kinds, ","))
	return err
}

// LogAlert records an alert decision and returns its id.
func (s *SQLite) LogAlert(ctx context.Context, ws int64, e AlertLogEntry) (int64, error) {
	res, err := s.w.ExecContext(ctx, `INSERT INTO alert_log (workspace_id, project_id, env, issue, kind, target, outcome, detail, ts_us)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, ws, e.Project, e.Env, e.Issue, e.Kind, e.Target, e.Outcome, e.Detail, e.At.UnixMicro())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SetAlertOutcome records how a delivery ended.
func (s *SQLite) SetAlertOutcome(ctx context.Context, ws, id int64, outcome, detail string) error {
	_, err := s.w.ExecContext(ctx, `UPDATE alert_log SET outcome = ?, detail = ? WHERE workspace_id = ? AND id = ?`, outcome, detail, ws, id)
	return err
}

// AlertedSince reports whether an alert like e already went (or is going) to its target after t.
// Another kind is other news (a new issue, then its verification) and does not count.
func (s *SQLite) AlertedSince(ctx context.Context, ws int64, e AlertLogEntry, t time.Time) (bool, error) {
	var ok bool
	err := s.r.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM alert_log WHERE workspace_id = ? AND project_id = ? AND env = ? AND issue = ?
		AND kind = ? AND target = ? AND outcome IN ('sent', 'sending') AND ts_us > ?)`,
		ws, e.Project, e.Env, e.Issue, e.Kind, e.Target, t.UnixMicro()).Scan(&ok)
	return ok, err
}

// RecentAlerts lists a workspace's latest alert decisions, newest first.
func (s *SQLite) RecentAlerts(ctx context.Context, ws int64, limit int) ([]AlertLogEntry, error) {
	out := []AlertLogEntry{}
	err := s.each(ctx, `SELECT project_id, env, issue, kind, target, outcome, detail, ts_us FROM alert_log
		WHERE workspace_id = ? ORDER BY ts_us DESC, id DESC LIMIT ?`, func(scan func(...any) error) error {
		var e AlertLogEntry
		var ts int64
		if err := scan(&e.Project, &e.Env, &e.Issue, &e.Kind, &e.Target, &e.Outcome, &e.Detail, &ts); err != nil {
			return err
		}
		e.At = fromUS(ts)
		out = append(out, e)
		return nil
	}, ws, limit)
	return out, err
}

// AlertOutcomes counts alert decisions since t on the whole server, by outcome (for /metrics).
func (s *SQLite) AlertOutcomes(ctx context.Context, since time.Time) (map[string]int, error) {
	out := map[string]int{}
	err := s.each(ctx, `SELECT outcome, COUNT(*) FROM alert_log WHERE ts_us > ? GROUP BY outcome`, func(scan func(...any) error) error {
		var o string
		var n int
		if err := scan(&o, &n); err != nil {
			return err
		}
		out[o] = n
		return nil
	}, since.UnixMicro())
	return out, err
}

// PruneAlerts forgets alert decisions older than t.
func (s *SQLite) PruneAlerts(ctx context.Context, t time.Time) error {
	_, err := s.w.ExecContext(ctx, `DELETE FROM alert_log WHERE ts_us < ?`, t.UnixMicro())
	return err
}

func splitList(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}
