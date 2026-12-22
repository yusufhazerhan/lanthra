package store

// Workspaces: groups of projects and the people who may see them, for a server that watches more
// than one team's or customer's apps. A server without workspaces works as before: everyone signed
// in sees every project.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const workspaceMigration = `CREATE TABLE workspaces (
	id         INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused, so old alert links cannot point at a new one
	name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	created_us INTEGER NOT NULL
);
CREATE TABLE workspace_projects (
	project_id   TEXT PRIMARY KEY, -- in one workspace at most
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	created_us   INTEGER NOT NULL
);
CREATE INDEX workspace_projects_ws ON workspace_projects(workspace_id);
CREATE TABLE workspace_members (
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	email        TEXT NOT NULL, -- lower case; matches an account by e-mail
	role         TEXT NOT NULL,
	created_us   INTEGER NOT NULL,
	PRIMARY KEY (workspace_id, email)
);
CREATE INDEX workspace_members_email ON workspace_members(email);
CREATE TABLE alert_settings (
	workspace_id   INTEGER PRIMARY KEY, -- 0: projects in no workspace
	repeat_minutes INTEGER NOT NULL,
	quiet_start    INTEGER NOT NULL, -- minutes after midnight; -1: no quiet hours
	quiet_end      INTEGER NOT NULL,
	tz             TEXT NOT NULL,
	lang           TEXT NOT NULL
);
CREATE TABLE alert_channels (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER NOT NULL,
	kind         TEXT NOT NULL,
	url          TEXT NOT NULL,
	secret       TEXT NOT NULL, -- signs plain web hooks; needed as it is, so it cannot be a hash
	kinds        TEXT NOT NULL, -- comma separated alert kinds
	created_us   INTEGER NOT NULL
);
CREATE INDEX alert_channels_ws ON alert_channels(workspace_id);
CREATE TABLE alert_prefs (
	workspace_id INTEGER NOT NULL,
	email        TEXT NOT NULL,
	kinds        TEXT NOT NULL, -- e-mail alerts this person wants; '' = none
	PRIMARY KEY (workspace_id, email)
);
CREATE TABLE alert_log (
	id           INTEGER PRIMARY KEY,
	workspace_id INTEGER NOT NULL,
	project_id   TEXT NOT NULL,
	env          TEXT NOT NULL,
	issue        INTEGER NOT NULL,
	kind         TEXT NOT NULL,
	target       TEXT NOT NULL, -- "email:<address>" or "channel:<id>"
	outcome      TEXT NOT NULL, -- sending, sent, failed, quiet, repeat
	detail       TEXT NOT NULL,
	ts_us        INTEGER NOT NULL
);
CREATE INDEX alert_log_issue ON alert_log(workspace_id, project_id, env, issue, target, ts_us);
CREATE INDEX alert_log_ts ON alert_log(workspace_id, ts_us);`

// Workspace is a group of projects and the people who may see them.
type Workspace struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	CreatedAt time.Time         `json:"created_at"`
	Projects  []string          `json:"projects"`
	Members   []WorkspaceMember `json:"members"`
}

// WorkspaceMember is a person's role in a workspace.
type WorkspaceMember struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// RoleOf is email's role in the workspace, "" when they are not a member.
func (w Workspace) RoleOf(email string) string {
	for _, m := range w.Members {
		if m.Email == normEmail(email) {
			return m.Role
		}
	}
	return ""
}

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func isForeignKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

// CreateWorkspace opens a workspace; ErrExists when the name is taken.
func (s *SQLite) CreateWorkspace(ctx context.Context, name string) (Workspace, error) {
	now := time.Now()
	res, err := s.w.ExecContext(ctx, `INSERT INTO workspaces (name, created_us) VALUES (?, ?)`, name, now.UnixMicro())
	if isUnique(err) {
		return Workspace{}, ErrExists
	}
	if err != nil {
		return Workspace{}, err
	}
	id, err := res.LastInsertId()
	return Workspace{ID: id, Name: name, CreatedAt: now, Projects: []string{}, Members: []WorkspaceMember{}}, err
}

// DeleteWorkspace removes a workspace with its memberships and alert settings. The projects'
// data stays; the projects are then in no workspace.
func (s *SQLite) DeleteWorkspace(ctx context.Context, id int64) error {
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	for _, table := range []string{"alert_settings", "alert_channels", "alert_prefs", "alert_log"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE workspace_id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// HasWorkspaces reports whether the server has any workspace.
func (s *SQLite) HasWorkspaces(ctx context.Context) (bool, error) {
	var ok bool
	err := s.r.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces)`).Scan(&ok)
	return ok, err
}

// Workspaces lists every workspace with its projects and members.
func (s *SQLite) Workspaces(ctx context.Context) ([]Workspace, error) {
	out := []Workspace{}
	at := map[int64]int{}
	err := s.each(ctx, `SELECT id, name, created_us FROM workspaces ORDER BY name`, func(scan func(...any) error) error {
		w := Workspace{Projects: []string{}, Members: []WorkspaceMember{}}
		var created int64
		if err := scan(&w.ID, &w.Name, &created); err != nil {
			return err
		}
		w.CreatedAt = fromUS(created)
		at[w.ID] = len(out)
		out = append(out, w)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// A workspace opened between the queries is not in at: skip its rows.
	err = s.each(ctx, `SELECT workspace_id, project_id FROM workspace_projects ORDER BY project_id`, func(scan func(...any) error) error {
		var id int64
		var p string
		if err := scan(&id, &p); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			out[i].Projects = append(out[i].Projects, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = s.each(ctx, `SELECT workspace_id, email, role FROM workspace_members ORDER BY email`, func(scan func(...any) error) error {
		var id int64
		var m WorkspaceMember
		if err := scan(&id, &m.Email, &m.Role); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			out[i].Members = append(out[i].Members, m)
		}
		return nil
	})
	return out, err
}

// each runs a read query and calls row for every row of the answer.
func (s *SQLite) each(ctx context.Context, query string, row func(scan func(...any) error) error, args ...any) error {
	rows, err := s.r.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// AddWorkspaceProject puts a project in a workspace: ErrExists when it is in one already,
// ErrNotFound when there is no such workspace.
func (s *SQLite) AddWorkspaceProject(ctx context.Context, workspace int64, project string) error {
	_, err := s.w.ExecContext(ctx, `INSERT INTO workspace_projects (project_id, workspace_id, created_us) VALUES (?, ?, ?)`,
		project, workspace, time.Now().UnixMicro())
	switch {
	case isUnique(err):
		return ErrExists
	case isForeignKey(err):
		return ErrNotFound
	}
	return err
}

// RemoveWorkspaceProject takes a project out of a workspace; its data stays.
func (s *SQLite) RemoveWorkspaceProject(ctx context.Context, workspace int64, project string) error {
	return s.deleteOne(ctx, `DELETE FROM workspace_projects WHERE workspace_id = ? AND project_id = ?`, workspace, project)
}

// SetWorkspaceMember adds a person to a workspace or changes their role there.
func (s *SQLite) SetWorkspaceMember(ctx context.Context, workspace int64, email, role string) error {
	_, err := s.w.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, email, role, created_us) VALUES (?, ?, ?, ?)
		ON CONFLICT (workspace_id, email) DO UPDATE SET role = excluded.role`, workspace, normEmail(email), role, time.Now().UnixMicro())
	if isForeignKey(err) {
		return ErrNotFound
	}
	return err
}

// RemoveWorkspaceMember takes a person out of a workspace.
func (s *SQLite) RemoveWorkspaceMember(ctx context.Context, workspace int64, email string) error {
	return s.deleteOne(ctx, `DELETE FROM workspace_members WHERE workspace_id = ? AND email = ?`, workspace, normEmail(email))
}

func (s *SQLite) deleteOne(ctx context.Context, query string, args ...any) error {
	res, err := s.w.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// WorkspaceOf is the workspace a project is in, 0 when it is in none.
func (s *SQLite) WorkspaceOf(ctx context.Context, project string) (int64, error) {
	var id int64
	err := s.r.QueryRowContext(ctx, `SELECT workspace_id FROM workspace_projects WHERE project_id = ?`, project).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ProjectMemberRole is email's role in the workspace project is in, "" when they are not a member
// of it or the project is in none.
func (s *SQLite) ProjectMemberRole(ctx context.Context, email, project string) (string, error) {
	var role string
	err := s.r.QueryRowContext(ctx, `SELECT m.role FROM workspace_projects p JOIN workspace_members m ON m.workspace_id = p.workspace_id
		WHERE p.project_id = ? AND m.email = ?`, project, normEmail(email)).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}
