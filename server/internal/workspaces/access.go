// Package workspaces decides who sees which project once a server has workspaces, and serves the
// settings screen where the server's admin opens them.
package workspaces

import (
	"context"
	"log/slog"

	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Store is what workspaces need from storage.
type Store interface {
	HasWorkspaces(ctx context.Context) (bool, error)
	Workspaces(ctx context.Context) ([]store.Workspace, error)
	CreateWorkspace(ctx context.Context, name string) (store.Workspace, error)
	DeleteWorkspace(ctx context.Context, id int64) error
	AddWorkspaceProject(ctx context.Context, workspace int64, project string) error
	RemoveWorkspaceProject(ctx context.Context, workspace int64, project string) error
	SetWorkspaceMember(ctx context.Context, workspace int64, email, role string) error
	RemoveWorkspaceMember(ctx context.Context, workspace int64, email string) error
	ProjectMemberRole(ctx context.Context, email, project string) (string, error)
}

// Access answers per-project role questions:
//   - no workspace on the server: roles are server-wide, everyone signed in sees every project;
//   - otherwise a person sees the projects of the workspaces they belong to, with their role
//     there, and a project in no workspace is seen by server admins only;
//   - a server admin sees and may do everything, so nobody can lock the owner out.
type Access struct {
	Store   Store
	Default string // the server's own project, listed even before it has data
	Log     *slog.Logger
}

// Active reports whether roles are per project. When storage cannot tell, it says yes: people
// then see less, never more.
func (a *Access) Active(ctx context.Context) bool {
	ok, err := a.Store.HasWorkspaces(ctx)
	if err != nil {
		a.warn(ctx, err)
		return true
	}
	return ok
}

// Role is u's role in project, "" when they may not see it.
func (a *Access) Role(ctx context.Context, u store.User, project string) string {
	if u.Role == auth.RoleAdmin || !a.Active(ctx) {
		return u.Role
	}
	role, err := a.Store.ProjectMemberRole(ctx, u.Email, project)
	if err != nil {
		a.warn(ctx, err)
		return ""
	}
	return role
}

// Projects lists the projects u sees through workspaces, so ones without data show in the panel.
func (a *Access) Projects(ctx context.Context, u store.User) []string {
	if !a.Active(ctx) {
		return nil
	}
	list, err := a.Store.Workspaces(ctx)
	if err != nil {
		a.warn(ctx, err)
		return nil
	}
	var out []string
	if u.Role == auth.RoleAdmin {
		out = append(out, a.Default)
	}
	for _, w := range list {
		if u.Role == auth.RoleAdmin || w.RoleOf(u.Email) != "" {
			out = append(out, w.Projects...)
		}
	}
	return out
}

func (a *Access) warn(ctx context.Context, err error) {
	if ctx.Err() == nil {
		a.Log.Warn("çalışma alanı üyeliği okunamadı", "hata", err)
	}
}
