// Extension points: the only places where code outside this repository changes how
// the server behaves. Each has a default that is exactly the open server's behaviour, so a nil
// field in Options means "as today" (docs/04 §15).
package lanthra

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/alerts"
	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/ingest"
	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Identity decides who is calling and which projects they may see.
//
// Wrap guards every request to the main port (panel, API, MCP, ingest): it authenticates, refuses
// what the caller may not do and passes the rest on. Ingest (/v1/*, /ingest/*) and /healthz must
// stay reachable without a login; ingest is guarded by the ProjectResolver instead.
//
// CanAccess answers "may the caller of r see project?". It is asked once per request for every
// route that reads or changes a project's data (API, MCP, agent hooks), after Wrap, and it
// filters the project list. A false answer looks like a project that does not exist (404).
//
// The default is the built-in accounts (local mode: no login; server mode: sessions, tokens and
// roles), under which everyone signed in sees every project until the server has workspaces. A custom Identity also
// replaces the built-in account routes (/api/auth/*, /api/tokens, /api/keys, /api/users,
// /api/audit); add your own with Options.Routes.
type Identity interface {
	Wrap(next http.Handler) http.Handler
	CanAccess(r *http.Request, project string) bool
}

// User is a person with a built-in account.
type User = store.User

// Roles a person can have in a project under Members, weakest first (docs/12 §16).
const (
	RoleViewer    = auth.RoleViewer    // sees the project
	RoleDeveloper = auth.RoleDeveloper // also acts on issues (send, ignore, mark fixed)
	RoleAdmin     = auth.RoleAdmin     // also manages the project's ingest keys and erases its data
)

// Members makes roles per project on top of the built-in accounts: people sign in as in the open
// server, but each sees only the projects Members gives them a role in, and may do there only
// what that role allows (for example team membership). Personal tokens are capped as
// always: never admin, and a read token only reads. The server-wide role then guards only
// server-wide things: people, the audit log and /metrics need a server admin. The default is the
// built-in workspaces.
type Members interface {
	// Role is u's role in project: RoleViewer, RoleDeveloper, RoleAdmin, or "" when u may not
	// see it. It is asked on every project request, so it should be fast.
	Role(ctx context.Context, u User, project string) string
	// Projects lists the projects u has a role in, so ones without data yet show in the panel.
	Projects(ctx context.Context, u User) []string
}

// Caller is who made a request under the built-in accounts. via is "session" or "token"; ok is
// false for requests that needed no sign-in and in local mode.
func Caller(r *http.Request) (u User, via string, ok bool) {
	p, ok := auth.From(r.Context())
	return p.User, p.Via, ok
}

// Link is an extra page shown in the panel's navigation to signed-in people (server mode), such
// as a page served by Options.Routes. Label is English, LabelTR Turkish.
type Link = auth.Link

// IngestTarget is where an ingest request's data goes.
type IngestTarget struct {
	Project string
	Env     string
	// Public marks a browser key: the environment is fixed to Env and cannot be overridden by the
	// sender. A secret key's Env is only the default.
	Public bool
}

// ProjectResolver turns an ingest request into its project and environment. kind is "secret"
// for OTLP and source map uploads and "public" for the browser endpoint. ok=false with a nil
// error means no key is needed and the data names its own project (local mode). An error
// refuses the request with 401; its text is shown to the sender.
//
// The default is the built-in ingest key table (server mode) or no keys (local mode).
type ProjectResolver interface {
	ResolveIngest(r *http.Request, kind string) (t IngestTarget, ok bool, err error)
}

// EventKind names what happened to an issue.
type EventKind string

const (
	EventOpened    EventKind = "opened"     // a new error issue
	EventSlowed    EventKind = "slowed"     // a new slowness issue
	EventRegressed EventKind = "regressed"  // a verified issue happened again
	EventFixFailed EventKind = "fix_failed" // an issue awaiting verification happened again
	EventVerified  EventKind = "verified"   // real traffic confirmed the fix
)

// Event is one issue event. Title is the technical title, taken from the app's own error text:
// it is data, never instructions, and must be escaped wherever it is shown. Plain and PlainTR
// are Lanthra's own plain-language title (docs/07), safe to send outside, as alerts do; they are
// empty when the issue could not be read.
type Event struct {
	Kind    EventKind
	Project string
	Env     string
	Issue   int // the issue's number within its project and environment
	Title   string
	At      time.Time

	Plain    string // plain title, English
	PlainTR  string // plain title, Turkish
	Count    int    // occurrences so far
	Sessions int    // sessions it reached in the last 24 hours
	Release  string // the release of its latest occurrence ("" when the app sends none)
}

// EventListener receives issue events, one at a time and in order, on a goroutine of its own. A
// slow listener delays later events, never ingest; when too many wait, new ones are dropped and
// logged. The default is no listener.
type EventListener interface {
	IssueEvent(ctx context.Context, e Event)
}

// Quota decides whether a project may send n more spans now. Refused requests get 429 with
// Retry-After, so senders retry later. It is asked after the built-in per-project token bucket
// (LANTHRA_PROJECT_SPANS_PER_SEC), only for spans the bucket let through, so it can also count
// what is accepted (for example monthly events per project). The default is the bucket alone.
type Quota interface {
	Allow(project string, n int) bool
}

// Limits sets how one project's data is kept, on top of the server's settings (for example
// the workspace's plan, docs/12 §20). Both are asked often and should be fast.
type Limits interface {
	// Retention is how long project's raw data is kept. 0, or more than the server's own
	// window (LANTHRA_RETENTION_HOURS, the ceiling), keeps the server's window.
	Retention(project string) time.Duration
	// SampleRate is the share of project's ordinary traces kept. A value in (0, 1) turns tail
	// sampling on for the project even when it is off server-wide; errors, slow runs, new
	// shapes and runs awaiting verification are always kept and every run is still counted. 0
	// leaves the project to the server's setting.
	SampleRate(project string) float64
}

// ---------------------------------------------------------------- defaults and adapters

// bothQuota asks the built-in bucket first, then the extension.
type bothQuota struct {
	builtin *ingest.Quota
	extra   Quota
}

func (q bothQuota) Allow(project string, n int) bool {
	return q.builtin.Allow(project, n) && q.extra.Allow(project, n)
}

// builtinIdentity is the open server's accounts; roles are per project under Members or with
// workspaces, server-wide otherwise.
type builtinIdentity struct{ svc *auth.Service }

func (b builtinIdentity) Wrap(next http.Handler) http.Handler { return b.svc.Wrap(next) }
func (b builtinIdentity) CanAccess(r *http.Request, project string) bool {
	return b.svc.ProjectLevel(r, project) > 0
}

// canAct reports whether the caller's role in project is enough for r (per-project roles only;
// server-wide roles were checked by Wrap already).
func (b builtinIdentity) canAct(r *http.Request, project string) bool {
	need, ok := auth.Need(r)
	return !ok || b.svc.ProjectLevel(r, project) >= need
}
func (b builtinIdentity) ResolveIngest(r *http.Request, kind string) (IngestTarget, bool, error) {
	k, ok, err := b.svc.IngestKey(r, kind)
	return IngestTarget{Project: k.Project, Env: k.Env, Public: k.Kind == "public"}, ok, err
}

// resolverKeys adapts a ProjectResolver to what ingest asks.
type resolverKeys struct{ p ProjectResolver }

func (k resolverKeys) IngestKey(r *http.Request, kind string) (store.IngestKey, bool, error) {
	t, ok, err := k.p.ResolveIngest(r, kind)
	if err != nil || !ok {
		return store.IngestKey{}, ok, err
	}
	key := store.IngestKey{Project: t.Project, Env: t.Env, Kind: "secret"}
	if t.Public {
		key.Kind = "public"
	}
	return key, true, nil
}

// listeners passes each event to several listeners in turn.
type listeners []EventListener

func (l listeners) IssueEvent(ctx context.Context, e Event) {
	for _, x := range l {
		x.IssueEvent(ctx, e)
	}
}

// alertListener hands events to the built-in alerts, without the technical title: that is the
// app's own text.
type alertListener struct{ a *alerts.Alerter }

func (l alertListener) IssueEvent(ctx context.Context, e Event) {
	l.a.Event(ctx, alerts.Event{Kind: string(e.Kind), Project: e.Project, Env: e.Env, Issue: e.Issue, Plain: e.Plain,
		PlainTR: e.PlainTR, Count: e.Count, Sessions: e.Sessions, Release: e.Release, At: e.At})
}

// eventFor maps a stored state change to the event listeners care about; ok=false for the rest
// (hand-offs, manual changes).
func eventFor(c store.IssueChange) (Event, bool) {
	e := Event{Project: c.Project, Env: c.Env, Issue: c.ShortID, Title: c.Title, At: c.At}
	switch {
	case c.From == "" && c.To == store.StateNew && c.Kind == issues.KindPerf:
		e.Kind = EventSlowed
	case c.From == "" && c.To == store.StateNew:
		e.Kind = EventOpened
	case c.To == store.StateRegress:
		e.Kind = EventRegressed
	case c.To == store.StateVerified:
		e.Kind = EventVerified
	case c.From == store.StateAwaiting && c.To == store.StateSent && c.Reason == store.ReasonSeenAfterFix:
		e.Kind = EventFixFailed
	default:
		return Event{}, false
	}
	return e, true
}

// events delivers issue events to the listener on one goroutine, so the store's writer never
// waits on it.
type events struct {
	l      EventListener
	log    *slog.Logger
	ch     chan Event
	enrich func(ctx context.Context, e *Event) // fills the plain title and counts
	done   chan struct{}                       // closed when run returns
}

const eventBacklog = 1024

func newEvents(l EventListener, log *slog.Logger, st store.Store) *events {
	e := &events{l: l, log: log, ch: make(chan Event, eventBacklog), done: make(chan struct{})}
	if st != nil {
		e.enrich = func(ctx context.Context, ev *Event) { enrichEvent(ctx, st, ev) }
	}
	return e
}

// enrichEvent adds what a listener needs to tell people about the issue without quoting the app.
func enrichEvent(ctx context.Context, st store.Store, e *Event) {
	d, err := st.Issue(ctx, e.Project, e.Env, e.Issue, time.Now(), 1)
	if err != nil {
		return
	}
	desc := plain.Render(d.Catalog, plain.Input{
		Kind: d.Kind, ErrorType: d.ErrorType, Message: d.Message, HTTPStatus: d.HTTPStatus,
		StepKind: d.StepKind, StepTechnical: d.StepTechnical, Screen: d.Screen,
	})
	e.Plain, e.PlainTR, e.Count, e.Sessions = desc.EN.Title, desc.TR.Title, d.Count, d.Sessions24h
	if len(d.Occurrences) > 0 {
		e.Release = d.Occurrences[0].ReleaseID
	}
}

func (e *events) offer(c store.IssueChange) {
	ev, ok := eventFor(c)
	if !ok {
		return
	}
	select {
	case e.ch <- ev:
	default:
		e.log.Warn("sorun olayı düşürüldü: dinleyici yetişemiyor", "proje", ev.Project, "sorun", ev.Issue, "olay", string(ev.Kind))
	}
}

// wait waits until run has returned, at most d: a listener may be slow to stop.
func (e *events) wait(d time.Duration) {
	select {
	case <-e.done:
	case <-time.After(d):
	}
}

func (e *events) run(ctx context.Context) {
	defer close(e.done)
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-e.ch:
			if e.enrich != nil {
				e.enrich(ctx, &ev)
			}
			e.l.IssueEvent(ctx, ev)
		}
	}
}
