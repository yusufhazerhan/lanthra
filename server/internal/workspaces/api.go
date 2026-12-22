package workspaces

// Workspaces over HTTP. A server admin opens them, gives them projects and people; everyone else
// reads their own. All of it needs a signed-in session: agents' tokens never see who is in what.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// projectRe is the rule for project names everywhere else (ingest keys, MCP).
var projectRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// API serves /api/workspaces.
type API struct {
	Store Store
	Audit func(r *http.Request, action, target, detail string)
}

// Register mounts the endpoints.
func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", a.list)
	mux.HandleFunc("POST /api/workspaces", admin(a.create))
	mux.HandleFunc("DELETE /api/workspaces/{id}", admin(a.remove))
	mux.HandleFunc("POST /api/workspaces/{id}/projects", admin(a.addProject))
	mux.HandleFunc("DELETE /api/workspaces/{id}/projects/{project}", admin(a.removeProject))
	mux.HandleFunc("POST /api/workspaces/{id}/members", admin(a.setMember))
	mux.HandleFunc("DELETE /api/workspaces/{id}/members/{email}", admin(a.removeMember))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"hata": msg})
}

func forbidden(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]string{"hata": "bu işlem için yetkin yok", "code": "forbidden"})
}

func admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.From(r.Context())
		if !ok || p.Via != "session" || p.User.Role != auth.RoleAdmin {
			forbidden(w)
			return
		}
		next(w, r)
	}
}

// list shows a server admin every workspace and others their own; only a workspace's admins see
// who else is in it.
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.From(r.Context())
	if !ok || p.Via != "session" {
		forbidden(w)
		return
	}
	all, err := a.Store.Workspaces(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	type seen struct {
		store.Workspace
		Role string `json:"role"` // the caller's role as a member, "" when not one
	}
	out := []seen{}
	for _, ws := range all {
		role := ws.RoleOf(p.User.Email)
		if p.User.Role != auth.RoleAdmin {
			if role == "" {
				continue
			}
			if role != auth.RoleAdmin {
				ws.Members = []store.WorkspaceMember{}
			}
		}
		out = append(out, seen{Workspace: ws, Role: role})
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": out})
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n == 0 || n > 80 || strings.ContainsAny(in.Name, "\r\n\t") {
		fail(w, http.StatusBadRequest, "çalışma alanına 1-80 karakterlik bir ad ver")
		return
	}
	ws, err := a.Store.CreateWorkspace(r.Context(), in.Name)
	if !answer(w, err, "bu adla bir çalışma alanı var") {
		return
	}
	a.Audit(r, "calisma_alani.acildi", ws.Name, "")
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.workspace(w, r)
	if !ok || !answer(w, a.Store.DeleteWorkspace(r.Context(), id), "") {
		return
	}
	a.Audit(r, "calisma_alani.silindi", name, "")
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (a *API) addProject(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.workspace(w, r)
	var in struct{ Project string }
	if !ok || !decode(w, r, &in) {
		return
	}
	in.Project = strings.ToLower(strings.TrimSpace(in.Project))
	if !projectRe.MatchString(in.Project) {
		fail(w, http.StatusBadRequest, "proje adı küçük harf, rakam, nokta, tire ya da alt çizgi olmalı (en çok 64)")
		return
	}
	if !answer(w, a.Store.AddWorkspaceProject(r.Context(), id, in.Project), "bu proje zaten bir çalışma alanında") {
		return
	}
	a.Audit(r, "calisma_alani.proje_eklendi", name, in.Project)
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (a *API) removeProject(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.workspace(w, r)
	if !ok || !answer(w, a.Store.RemoveWorkspaceProject(r.Context(), id, r.PathValue("project")), "") {
		return
	}
	a.Audit(r, "calisma_alani.proje_cikarildi", name, r.PathValue("project"))
	writeJSON(w, http.StatusOK, map[string]any{})
}

// setMember adds a person or changes their role. They need no account yet: the role applies from
// their first sign-in.
func (a *API) setMember(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.workspace(w, r)
	var in struct{ Email, Role string }
	if !ok || !decode(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if m, err := mail.ParseAddress(in.Email); err != nil || m.Address != in.Email || len(in.Email) > 254 {
		fail(w, http.StatusBadRequest, "geçerli bir e-posta gir")
		return
	}
	if !auth.ValidRole(in.Role) {
		fail(w, http.StatusBadRequest, `rol "admin", "developer" ya da "viewer" olmalı`)
		return
	}
	if !answer(w, a.Store.SetWorkspaceMember(r.Context(), id, in.Email, in.Role), "") {
		return
	}
	a.Audit(r, "calisma_alani.uye_atandi", name, in.Email+" "+in.Role)
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (a *API) removeMember(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.workspace(w, r)
	if !ok || !answer(w, a.Store.RemoveWorkspaceMember(r.Context(), id, r.PathValue("email")), "") {
		return
	}
	a.Audit(r, "calisma_alani.uye_cikarildi", name, r.PathValue("email"))
	writeJSON(w, http.StatusOK, map[string]any{})
}

// workspace resolves the workspace a request names; the name goes into the audit log.
func (a *API) workspace(w http.ResponseWriter, r *http.Request) (id int64, name string, ok bool) {
	id, _ = strconv.ParseInt(r.PathValue("id"), 10, 64)
	all, err := a.Store.Workspaces(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return 0, "", false
	}
	for _, ws := range all {
		if ws.ID == id {
			return id, ws.Name, true
		}
	}
	fail(w, http.StatusNotFound, "çalışma alanı bulunamadı")
	return 0, "", false
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "gövde okunamadı")
		return false
	}
	return true
}

// answer writes the error for err and reports whether the caller may go on.
func answer(w http.ResponseWriter, err error, exists string) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "çalışma alanı, proje ya da kişi bulunamadı")
	case errors.Is(err, store.ErrExists):
		fail(w, http.StatusConflict, exists)
	default:
		fail(w, http.StatusInternalServerError, err.Error())
	}
	return false
}
