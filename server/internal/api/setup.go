package api

// Setup status (F11.14): what the server can see of the setup, for the panel's Setup screen. The
// project-side checks (files, package versions) live in `lanthra doctor`, which runs in the project.

import (
	"net/http"
	"sync/atomic"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Activity remembers when the agent last talked to Lanthra. Kept in memory: a restart forgets it,
// which only means the screen says "not yet" until the agent's next call.
type Activity struct {
	mcp  atomic.Int64 // unix micro of the last /mcp request
	hook atomic.Int64 // unix micro of the last hook call
}

func (a *Activity) MarkMCP()  { a.mcp.Store(time.Now().UnixMicro()) }
func (a *Activity) markHook() { a.hook.Store(time.Now().UnixMicro()) }

func micro(v int64) *time.Time {
	if v == 0 {
		return nil
	}
	t := time.UnixMicro(v)
	return &t
}

// TrackMCP wraps the MCP handler so the Setup screen can show the agent is connected.
func (a *Activity) TrackMCP(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.MarkMCP()
		h.ServeHTTP(w, r)
	})
}

type setupCheck struct {
	ID     string     `json:"id"`
	Status string     `json:"status"` // ok, warn, wait (not yet), na (nothing to check)
	At     *time.Time `json:"at,omitempty"`
	N      int        `json:"n,omitempty"`
	Of     int        `json:"of,omitempty"`
	Detail string     `json:"detail,omitempty"`
}

func (a *API) setup(w http.ResponseWriter, r *http.Request) {
	project, env := a.scope(r)
	ctx := r.Context()
	services, err := a.Store.Services(ctx, project, env)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	var server, browser *time.Time
	var serverStack string
	for i := range services {
		s := &services[i]
		if s.Stack == "browser" {
			if browser == nil {
				browser = &s.LastSeen
			}
		} else if server == nil {
			server, serverStack = &s.LastSeen, s.Stack
		}
	}
	check := func(id string, at *time.Time, detail string) setupCheck {
		if at == nil {
			return setupCheck{ID: id, Status: "wait"}
		}
		return setupCheck{ID: id, Status: "ok", At: at, Detail: detail}
	}
	checks := []setupCheck{
		check("app_server", server, serverStack),
		check("browser", browser, ""),
	}

	// Code locations: open issues whose top frame was found in the user's code.
	loc := setupCheck{ID: "locations", Status: "na"}
	if list, err := a.Store.Issues(ctx, project, env, time.Now()); err == nil {
		for _, is := range list {
			if !openState(is.State) || is.Kind == "http" { // failing responses have no stack
				continue
			}
			loc.Of++
			if is.TopFrame != nil && is.TopFrame.InApp && is.TopFrame.Resolved {
				loc.N++
			}
		}
		switch {
		case loc.Of == 0:
		case loc.N == loc.Of:
			loc.Status = "ok"
		default:
			loc.Status = "warn"
		}
	}
	checks = append(checks, loc)
	if a.Activity != nil {
		checks = append(checks,
			check("agent_tools", micro(a.Activity.mcp.Load()), ""),
			check("agent_hooks", micro(a.Activity.hook.Load()), ""))
	}
	if services == nil {
		services = []store.ServiceInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "env": env, "checks": checks, "services": services})
}
