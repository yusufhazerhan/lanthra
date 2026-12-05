package store

import (
	"context"
	"time"
)

// ServiceInfo is one service that sent data: the setup screen uses it to show what is connected.
type ServiceInfo struct {
	Service    string    `json:"service"`
	Stack      string    `json:"stack"`
	SDKName    string    `json:"sdk_name,omitempty"`
	SDKVersion string    `json:"sdk_version,omitempty"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
}

// Services lists the project's services, most recently seen first.
func (s *SQLite) Services(ctx context.Context, project, env string) ([]ServiceInfo, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT service, stack, sdk_name, sdk_version, first_seen, last_seen
		FROM services WHERE project_id = ? AND env = ? ORDER BY last_seen DESC`, project, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ServiceInfo
	for rows.Next() {
		var si ServiceInfo
		var first, last int64
		if err := rows.Scan(&si.Service, &si.Stack, &si.SDKName, &si.SDKVersion, &first, &last); err != nil {
			return nil, err
		}
		si.FirstSeen, si.LastSeen = time.UnixMicro(first), time.UnixMicro(last)
		out = append(out, si)
	}
	return out, rows.Err()
}

// EnvInfo is one environment a project has data in.
type EnvInfo struct {
	Env      string    `json:"env"`
	LastSeen time.Time `json:"last_seen"`
}

// Envs lists the project's environments, most recently active first.
func (s *SQLite) Envs(ctx context.Context, project string) ([]EnvInfo, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT env, MAX(last_seen) FROM services WHERE project_id = ? GROUP BY env ORDER BY 2 DESC`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EnvInfo
	for rows.Next() {
		var e EnvInfo
		var last int64
		if err := rows.Scan(&e.Env, &last); err != nil {
			return nil, err
		}
		e.LastSeen = time.UnixMicro(last)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ProjectInfo is one project that sent data.
type ProjectInfo struct {
	Project  string    `json:"project"`
	LastSeen time.Time `json:"last_seen,omitzero"` // zero for a project without data yet
	Role     string    `json:"role,omitempty"`     // the caller's role there, when roles are per project
	Sampling bool      `json:"sampling,omitempty"` // its own limits sample its ordinary traces
}

// Projects lists every project with data, most recently active first (the panel's selector).
func (s *SQLite) Projects(ctx context.Context) ([]ProjectInfo, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT project_id, MAX(last_seen) FROM services GROUP BY project_id ORDER BY 2 DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectInfo
	for rows.Next() {
		var p ProjectInfo
		var last int64
		if err := rows.Scan(&p.Project, &last); err != nil {
			return nil, err
		}
		p.LastSeen = time.UnixMicro(last)
		out = append(out, p)
	}
	return out, rows.Err()
}
