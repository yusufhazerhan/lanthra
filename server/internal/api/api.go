// Package api serves Lanthra's REST API. F1 needs only health and raw reads (F1.18, F1.23).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/dispatch"
	"github.com/yusufhazerhan/lanthra/server/internal/ingest"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/scrub"
	"github.com/yusufhazerhan/lanthra/server/internal/sourcemaps"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Version is set at build time with -ldflags "-X .../api.Version=...".
var Version = "dev"

// API holds what the handlers need.
type API struct {
	Store         store.Store
	QueueFill     func() float64
	Counters      *ingest.Counters
	SchemaVersion int
	Project, Env  string
	Lang          string // default prompt language (LANTHRA_LANG)
	Started       time.Time

	Activity *Activity // agent activity for the Setup screen (optional)
	// Audit records who did what in server mode (nil or a no-op in local mode).
	Audit func(r *http.Request, action, target, detail string)
	// UserSalt hashes end-user ids the same way ingest does, so deletion by user can find them.
	UserSalt string
	// Maps lists uploaded source maps (GET /api/sourcemaps); optional.
	Maps *sourcemaps.Store
	// QuotaRejected counts spans refused by the per-project quota (for /metrics).
	QuotaRejected func() int64
	// ServerMode hides the project and environment from GET /api/version, which needs no
	// login there so doctor can compare versions.
	ServerMode bool
	// CanAccess answers whether the caller may see a project (nil: everyone sees everything).
	CanAccess func(r *http.Request, project string) bool
	// Sampling reports whether a project's ordinary traces are being sampled because of its own
	// limits (set by a program that embeds the server); the panel says so (docs/04 §15).
	Sampling func(project string) bool
	// CanAct answers whether the caller's role in a project they can see is enough for this
	// request (nil: the server-wide role, checked before the API, decides). false answers 403.
	CanAct func(r *http.Request, project string) bool
	// MoreProjects lists projects the caller may see that may have no data yet (nil: none).
	MoreProjects func(r *http.Request) []string
	// RoleIn names the caller's role in a project when roles are per project ("" otherwise), so
	// the panel shows only what the caller may do there.
	RoleIn func(r *http.Request, project string) string
	// AlertOutcomes counts alert decisions since a time, by outcome, for /metrics; nil: no alerts.
	AlertOutcomes func(ctx context.Context, since time.Time) (map[string]int, error)

	hooks *hookSessions // per agent session: what it has already been told
}

var traceIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Route is one endpoint. Scoped routes read or change one project's data, named by the
// ?project= parameter (default: the server's own); each asks CanAccess before it runs, so no
// route can forget the check (docs/04 §15).
type Route struct {
	Pattern string
	Scoped  bool
	handle  http.HandlerFunc
}

// Routes lists the endpoints Register mounts.
func (a *API) Routes() []Route {
	return []Route{
		{"POST /api/hooks/{agent}/{event}", true, a.hook},
		{"GET /api/setup", true, a.setup},
		{"GET /api/envs", true, a.envs},
		{"GET /api/projects", false, a.projects}, // filtered by CanAccess instead
		{"POST /api/data/erase", true, a.erase},
		{"GET /api/sourcemaps", true, a.sourcemapList},
		{"GET /metrics", false, a.metrics}, // server-wide counters, no project data
		{"GET /healthz", false, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"durum": "canli"})
		}},
		{"GET /readyz", false, a.ready},
		{"GET /api/version", false, a.version},
		{"GET /api/traces", true, a.traces},
		{"GET /api/traces/{id}", true, a.trace},
		{"GET /api/flows", true, a.flowList},
		{"GET /api/flows/{id}", true, a.flowDetail},
		{"GET /api/issues", true, a.issueList},
		{"GET /api/issues/{n}", true, a.issueDetail},
		{"POST /api/issues/{n}/state", true, a.issueState},
		{"GET /api/issues/{n}/prompt", true, a.issuePrompt},
		{"POST /api/issues/{n}/dispatch", true, a.issueDispatch},
	}
}

// Register mounts the endpoints.
func (a *API) Register(mux *http.ServeMux) {
	a.hooks = &hookSessions{}
	for _, rt := range a.Routes() {
		h := rt.handle
		if rt.Scoped {
			h = a.guard(h)
		}
		mux.HandleFunc(rt.Pattern, h)
	}
	// Unknown API paths answer 404 in JSON instead of falling through to the panel's page.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "böyle bir API yolu yok", "code": "not_found"})
	})
}

// RequestProject is the project a request is about: ?project=, else def. API, MCP and agent
// hooks all read it here, so the access check and the handler always agree.
func RequestProject(r *http.Request, def string) string {
	if p := r.URL.Query().Get("project"); p != "" {
		return p
	}
	return def
}

// Allowed reports whether the caller of r may see project.
func (a *API) Allowed(r *http.Request, project string) bool {
	return a.CanAccess == nil || a.CanAccess(r, project)
}

// NotFoundProject answers a request for a project the caller may not see exactly as for one that
// does not exist, so the answer does not reveal which projects exist.
func NotFoundProject(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu proje yok ya da görme yetkin yok", "code": "project_not_found"})
}

// Forbidden answers a request whose caller sees the project but may not do this there.
func Forbidden(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]string{"hata": "bu işlem için yetkin yok", "code": "forbidden"})
}

func (a *API) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project := RequestProject(r, a.Project)
		if !a.Allowed(r, project) {
			NotFoundProject(w)
			return
		}
		if a.CanAct != nil && !a.CanAct(r, project) {
			Forbidden(w)
			return
		}
		next(w, r)
	}
}

func (a *API) lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l == "tr" || l == "en" {
		return l
	}
	if a.Lang != "" {
		return a.Lang
	}
	return "en"
}

// issuePrompt previews the prompt without sending (the user sees it before anything goes out).
func (a *API) issuePrompt(w http.ResponseWriter, r *http.Request) {
	n, ok := a.issueNumber(w, r)
	if !ok {
		return
	}
	project, env := a.scope(r)
	res, err := dispatch.Build(r.Context(), a.Store, project, env, n, a.lang(r), r.URL.Query().Get("note"), true,
		dispatch.Options{Live: a.ServerMode, Cwd: r.URL.Query().Get("cwd")})
	a.writeBuild(w, res, err)
}

// issueDispatch records a hand-off ("Claude'a gönder", copy, VS Code) and returns the prompt
// and links; the issue moves to Gönderildi.
func (a *API) issueDispatch(w http.ResponseWriter, r *http.Request) {
	n, ok := a.issueNumber(w, r)
	if !ok {
		return
	}
	var body struct {
		Via  string `json:"via"`
		Note string `json:"note"`
		Lang string `json:"lang"`
		Cwd  string `json:"cwd"` // the project's folder on the developer's computer (live servers)
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch body.Via {
	case "baglanti", "vscode", "kopya", "mcp":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": `via: "baglanti", "vscode", "kopya" ya da "mcp" olmalı`})
		return
	}
	lang := body.Lang
	if lang != "tr" && lang != "en" {
		lang = a.lang(r)
	}
	project, env := a.scope(r)
	res, err := dispatch.Build(r.Context(), a.Store, project, env, n, lang, body.Note, true,
		dispatch.Options{Live: a.ServerMode, Cwd: body.Cwd})
	if err != nil {
		a.writeBuild(w, res, err)
		return
	}
	if err := a.Store.RecordDispatch(r.Context(), project, env, n, body.Via, body.Note); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrBadTransition) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"hata": err.Error()})
		return
	}
	a.audit(r, "sorun.gonderildi", project+"#"+strconv.Itoa(n), body.Via)
	writeJSON(w, http.StatusOK, res)
}

func (a *API) writeBuild(w http.ResponseWriter, res dispatch.Result, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu numarayla sorun yok"})
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

func (a *API) issueList(w http.ResponseWriter, r *http.Request) {
	project, env := a.scope(r)
	list, err := a.Store.Issues(r.Context(), project, env, time.Now())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	if list == nil {
		list = []store.IssueSummary{}
	}
	for i := range list {
		describe(&list[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"sorunlar": list})
}

func (a *API) issueNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": "sorun numarası pozitif bir tam sayı olmalı (ör. 12)"})
		return 0, false
	}
	return n, true
}

func (a *API) issueDetail(w http.ResponseWriter, r *http.Request) {
	n, ok := a.issueNumber(w, r)
	if !ok {
		return
	}
	project, env := a.scope(r)
	d, err := a.Store.Issue(r.Context(), project, env, n, time.Now(), 20)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu numarayla sorun yok"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	describe(&d.IssueSummary)
	ds, _ := a.Store.Dispatches(r.Context(), project, env, n)
	writeJSON(w, http.StatusOK, struct {
		store.IssueDetail
		Dispatches []store.Dispatch `json:"dispatches"`
	}{d, ds})
}

// describe fills the plain-language texts (F6) from the stored catalog match.
func describe(is *store.IssueSummary) {
	d := plain.Render(is.Catalog, plain.Input{
		Kind: is.Kind, ErrorType: is.ErrorType, Message: is.Message, HTTPStatus: is.HTTPStatus,
		StepKind: is.StepKind, StepTechnical: is.StepTechnical, Screen: is.Screen,
	})
	is.Plain = &d
}

var stateCodes = map[string]string{
	"yeni": store.StateNew, "gonderildi": store.StateSent, "duzeltme_bekleniyor": store.StateAwaiting,
	"dogrulandi": store.StateVerified, "tekrarladi": store.StateRegress, "yok_sayildi": store.StateIgnored,
}

func (a *API) issueState(w http.ResponseWriter, r *http.Request) {
	n, ok := a.issueNumber(w, r)
	if !ok {
		return
	}
	var body struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.State == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": `gövde {"state": "Yok sayıldı"} biçiminde olmalı`})
		return
	}
	// ASCII codes are accepted too: scripts and agents on non-UTF-8 shells mangle "ı".
	if s, ok := stateCodes[body.State]; ok {
		body.State = s
	}
	project, env := a.scope(r)
	err := a.Store.SetIssueState(r.Context(), project, env, n, body.State, body.Reason, true)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu numarayla sorun yok"})
	case errors.Is(err, store.ErrBadTransition):
		writeJSON(w, http.StatusConflict, map[string]string{"hata": err.Error()})
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
	default:
		a.audit(r, "sorun.durum", project+"#"+strconv.Itoa(n), body.State)
		writeJSON(w, http.StatusOK, map[string]any{"numara": n, "state": body.State})
	}
}

var flowIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (a *API) scope(r *http.Request) (string, string) {
	project, env := RequestProject(r, a.Project), r.URL.Query().Get("env")
	if env == "" {
		env = a.Env
	}
	return project, env
}

func (a *API) flowList(w http.ResponseWriter, r *http.Request) {
	project, env := a.scope(r)
	list, err := a.Store.Flows(r.Context(), project, env, time.Now())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"akislar": list})
}

func (a *API) flowDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !flowIDRe.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": "akış kimliği 32 karakter küçük harf onaltılık olmalı"})
		return
	}
	project, env := a.scope(r)
	d, err := a.Store.Flow(r.Context(), project, env, id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu kimlikle akış yok"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.Stats(r.Context())
	fill := a.QueueFill()
	code := http.StatusOK
	durum := "hazir"
	if err != nil {
		code, durum = http.StatusServiceUnavailable, "depolama okunamıyor: "+err.Error()
	} else if fill > 0.9 {
		code, durum = http.StatusServiceUnavailable, "yazma kuyruğu neredeyse dolu"
	}
	writeJSON(w, code, map[string]any{
		"durum":          durum,
		"kuyruk_doluluk": fill,
		"depolama":       st,
		"alim": map[string]int64{
			"istek":      a.Counters.Requests.Load(),
			"span":       a.Counters.Spans.Load(),
			"istisna":    a.Counters.Exceptions.Load(),
			"reddedilen": a.Counters.Rejected.Load(),
			"bozuk":      a.Counters.Malformed.Load(),
		},
		"calisma_suresi_sn": int(time.Since(a.Started).Seconds()),
	})
}

func (a *API) traces(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	project, env := a.scope(r)
	out, err := a.Store.RecentTraces(r.Context(), project, env, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	if out == nil {
		out = []store.TraceSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"izler": out})
}

type spanJSON struct {
	SpanID        string            `json:"span_id"`
	ParentSpanID  string            `json:"parent_span_id,omitempty"`
	Service       string            `json:"service"`
	Name          string            `json:"name"`
	Kind          int               `json:"kind"`
	Start         time.Time         `json:"start"`
	DurationUS    int64             `json:"duration_us"`
	Status        int               `json:"status"`
	StatusMessage string            `json:"status_message,omitempty"`
	HTTPMethod    string            `json:"http_method,omitempty"`
	HTTPRoute     string            `json:"http_route,omitempty"`
	HTTPStatus    int               `json:"http_status,omitempty"`
	URLPath       string            `json:"url_path,omitempty"`
	URLQuery      string            `json:"url_query,omitempty"`
	ServerAddress string            `json:"server_address,omitempty"`
	DBSystem      string            `json:"db_system,omitempty"`
	DBCollection  string            `json:"db_collection,omitempty"`
	DBOperation   string            `json:"db_operation,omitempty"`
	DBQuery       string            `json:"db_query,omitempty"`
	Attrs         map[string]string `json:"attrs,omitempty"`
}

type exceptionJSON struct {
	SpanID     string    `json:"span_id"`
	TS         time.Time `json:"ts"`
	Source     string    `json:"source"`
	Type       string    `json:"type"`
	Message    string    `json:"message"`
	Stacktrace string    `json:"stacktrace,omitempty"`
}

func (a *API) trace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !traceIDRe.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": "iz kimliği 32 karakter küçük harf onaltılık olmalı"})
		return
	}
	spans, exs, err := a.Store.Trace(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	// Trace ids are global; the trace must belong to the project in scope (isolation, F13.7).
	project, _ := a.scope(r)
	if len(spans) == 0 || spans[0].ProjectID != project {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu kimlikle iz yok"})
		return
	}
	out := map[string]any{"trace_id": id, "spans": toSpans(spans), "exceptions": toExceptions(exs)}
	writeJSON(w, http.StatusOK, out)
}

func toSpans(in []model.Span) []spanJSON {
	out := make([]spanJSON, len(in))
	for i, s := range in {
		out[i] = spanJSON{s.SpanID, s.ParentSpanID, s.Service, s.Name, s.Kind, s.Start, s.DurationUS, s.Status,
			s.StatusMessage, s.HTTPMethod, s.HTTPRoute, s.HTTPStatus, s.URLPath, s.URLQuery, s.ServerAddress,
			s.DBSystem, s.DBCollection, s.DBOperation, s.DBQuery, s.Attrs}
	}
	return out
}

func toExceptions(in []model.Exception) []exceptionJSON {
	out := make([]exceptionJSON, len(in))
	for i, e := range in {
		out[i] = exceptionJSON{e.SpanID, e.TS, e.Source, e.Type, e.Message, e.StacktraceRaw}
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// projects lists the projects with data, for the panel's project selector.
func (a *API) projects(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.Projects(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	visible := []store.ProjectInfo{}
	seen := map[string]bool{}
	for _, p := range list {
		if a.Allowed(r, p.Project) {
			visible = append(visible, p)
			seen[p.Project] = true
		}
	}
	if a.MoreProjects != nil {
		for _, p := range a.MoreProjects(r) {
			if !seen[p] && a.Allowed(r, p) {
				visible = append(visible, store.ProjectInfo{Project: p})
				seen[p] = true
			}
		}
	}
	for i := range visible {
		if a.RoleIn != nil {
			visible[i].Role = a.RoleIn(r, visible[i].Project)
		}
		if a.Sampling != nil {
			visible[i].Sampling = a.Sampling(visible[i].Project)
		}
	}
	def := a.Project
	if !a.Allowed(r, def) {
		def = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"default": def, "projects": visible})
}

// envs lists the environments the panel can switch between; "default" is the server's own.
func (a *API) envs(w http.ResponseWriter, r *http.Request) {
	project, _ := a.scope(r)
	list, err := a.Store.Envs(r.Context(), project)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	if list == nil {
		list = []store.EnvInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "default": a.Env, "envs": list})
}

// erase deletes one person's data: {"session": "..."} or {"user": "<the app's own user id>"}.
// The user id is hashed here exactly as at ingest; the raw id is never stored or logged.
func (a *API) erase(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Session string `json:"session"`
		User    string `json:"user"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Session == "") == (body.User == "") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"hata": `gövde {"session": "..."} ya da {"user": "..."} olmalı (yalnız biri)`})
		return
	}
	project, _ := a.scope(r)
	by, value, target := "session", strings.TrimSpace(body.Session), "oturum "+strings.TrimSpace(body.Session)
	if body.User != "" {
		by, value = "user", scrub.UserID(a.UserSalt, strings.TrimSpace(body.User))
		target = "kullanıcı " + value // the hash, never the raw id
	}
	res, err := a.Store.EraseBy(r.Context(), project, by, value)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	a.audit(r, "veri.silindi", project+" "+target, fmt.Sprintf("%d iz, %d span", res.Traces, res.Spans))
	writeJSON(w, http.StatusOK, res)
}

// sourcemapList shows which releases have uploaded maps (doctor and the Setup screen).
func (a *API) sourcemapList(w http.ResponseWriter, r *http.Request) {
	project, _ := a.scope(r)
	var list []sourcemaps.Release
	if a.Maps != nil {
		var err error
		if list, err = a.Maps.Releases(project); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
			return
		}
	}
	if list == nil {
		list = []sourcemaps.Release{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "releases": list})
}

// metrics serves the server's own health in Prometheus text format (F12.24).
func (a *API) metrics(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.Stats(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	dropped, _ := a.Store.DroppedCount(r.Context(), time.Now().Add(-24*time.Hour))
	var quota int64
	if a.QuotaRejected != nil {
		quota = a.QuotaRejected()
	}
	fill := 0.0
	if a.QueueFill != nil {
		fill = a.QueueFill()
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m := func(name, help, typ string, v any) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, typ, name, v)
	}
	if a.Counters != nil {
		m("lanthra_ingest_requests_total", "Ingest requests received.", "counter", a.Counters.Requests.Load())
		m("lanthra_ingest_spans_total", "Spans accepted.", "counter", a.Counters.Spans.Load())
		m("lanthra_ingest_exceptions_total", "Exceptions accepted.", "counter", a.Counters.Exceptions.Load())
		m("lanthra_ingest_rejected_spans_total", "Spans refused because the write queue was full.", "counter", a.Counters.Rejected.Load())
		m("lanthra_ingest_malformed_total", "Bodies that could not be decoded.", "counter", a.Counters.Malformed.Load())
	}
	m("lanthra_ingest_quota_rejected_spans_total", "Spans refused by the per-project quota.", "counter", quota)
	m("lanthra_queue_fill_ratio", "How full the write queue is (0-1).", "gauge", fill)
	m("lanthra_store_spans", "Spans stored.", "gauge", st.Spans)
	m("lanthra_store_size_bytes", "Database size on disk.", "gauge", st.SizeBytes)
	m("lanthra_sampling_dropped_traces_24h", "Traces dropped by tail sampling in the last 24 hours.", "gauge", dropped)
	if a.AlertOutcomes != nil {
		if out, err := a.AlertOutcomes(r.Context(), time.Now().Add(-24*time.Hour)); err == nil {
			fmt.Fprint(w, "# HELP lanthra_alerts_24h Alerts in the last 24 hours, by outcome.\n# TYPE lanthra_alerts_24h gauge\n")
			for _, o := range []string{"sent", "failed", "quiet", "repeat", "sending"} {
				fmt.Fprintf(w, "lanthra_alerts_24h{outcome=%q} %d\n", o, out[o])
			}
		}
	}
	m("lanthra_uptime_seconds", "Seconds since the server started.", "gauge", int(time.Since(a.Started).Seconds()))
}

func (a *API) audit(r *http.Request, action, target, detail string) {
	if a.Audit != nil {
		a.Audit(r, action, target, detail)
	}
}

// version reports the server and schema version. Locally it also names the project and
// environment so doctor can spot a panel showing another app; in server mode the route needs
// no login, so those stay out.
func (a *API) version(w http.ResponseWriter, _ *http.Request) {
	v := map[string]any{"surum": Version, "sema": a.SchemaVersion}
	if !a.ServerMode {
		v["proje"], v["ortam"] = a.Project, a.Env
	}
	writeJSON(w, http.StatusOK, v)
}
