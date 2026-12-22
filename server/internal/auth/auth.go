package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Roles, weakest first (docs/12 §16). They are server-wide unless ProjectRole makes them per
// project.
const (
	RoleViewer    = "viewer"
	RoleDeveloper = "developer"
	RoleAdmin     = "admin"
)

// Access levels a request needs.
const (
	LevelRead  = 1 // see everything
	LevelWrite = 2 // act on issues (send, ignore, mark fixed), MCP write tools
	LevelAdmin = 3 // keys, users, audit log
)

func roleLevel(role string) int {
	switch role {
	case RoleAdmin:
		return LevelAdmin
	case RoleDeveloper:
		return LevelWrite
	case RoleViewer:
		return LevelRead
	}
	return 0
}

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool { return roleLevel(r) > 0 }

const (
	CookieName      = "lanthra_session"
	SessionIdle     = 12 * time.Hour
	SessionAbsolute = 7 * 24 * time.Hour
	lockAfter       = 5                // failures from one caller before the account locks for it
	globalLockAfter = 50               // failures from anywhere before the account locks for all
	lockFor         = 15 * time.Minute // how long it stays locked
	ipFailLimit     = 20               // failed logins per IP per window
	ipWindow        = 15 * time.Minute
)

// Store is what auth needs from storage.
type Store interface {
	CountUsers(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, email, name, passHash, role string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	UserByID(ctx context.Context, id int64) (store.User, error)
	Users(ctx context.Context) ([]store.User, error)
	RecordLogin(ctx context.Context, id int64, ok bool, lockUntil time.Time) error
	SetPassword(ctx context.Context, id int64, passHash string) error
	CreateSession(ctx context.Context, idHash string, userID int64, ip string) error
	Session(ctx context.Context, idHash string, idle, absolute time.Duration) (store.User, error)
	DeleteSession(ctx context.Context, idHash string) error
	CreateToken(ctx context.Context, hash, prefix string, userID int64, name, scope string, expires time.Time) (store.Token, error)
	TokenUser(ctx context.Context, hash string) (store.Token, store.User, error)
	Tokens(ctx context.Context, userID int64) ([]store.Token, error)
	RevokeToken(ctx context.Context, id, userID int64) error
	UpdateUser(ctx context.Context, id int64, role string, disabled bool) error
	CreateIngestKey(ctx context.Context, hash, prefix, kind, project, env, name string) (store.IngestKey, error)
	IngestKeyByHash(ctx context.Context, hash string) (store.IngestKey, error)
	TouchIngestKey(ctx context.Context, id int64)
	IngestKeys(ctx context.Context) ([]store.IngestKey, error)
	RevokeIngestKey(ctx context.Context, id int64, grace time.Duration) (store.IngestKey, error)
	Audit(ctx context.Context, e store.AuditEntry) error
	AuditLog(ctx context.Context, limit int) ([]store.AuditEntry, error)
}

// Service holds server-mode security state. A nil *Service, or one with Enabled false, means
// local mode: everything is allowed.
type Service struct {
	Store          Store
	Enabled        bool // LANTHRA_MODE=server
	Log            *slog.Logger
	TrustedProxies []netip.Prefix // LANTHRA_TRUSTED_PROXIES
	DefaultEnv     string         // default environment for new ingest keys
	AllowedHosts   []string       // LANTHRA_ALLOWED_HOSTS: extra host names local mode answers on
	// ProjectRole, when set, makes roles per project (a program that embeds the server: for example team membership,
	// docs/04 §15): it returns u's role in project, or "" when u may not see it. The server-wide
	// role then only guards server-wide things (people, audit log, metrics); nil keeps roles
	// server-wide.
	ProjectRole func(ctx context.Context, u store.User, project string) string
	// PerProject, when set, says whether ProjectRole applies now: the built-in workspaces turn it
	// on with the first workspace. nil means always.
	PerProject func(ctx context.Context) bool
	// Links are extra pages the panel shows in its navigation for signed-in people.
	Links []Link

	mu        sync.Mutex
	setupCode string // set while no account exists
	ipFails   map[string][]time.Time
	keyCache  map[string]cachedKey
}

type cachedKey struct {
	key     store.IngestKey
	ok      bool
	fetched time.Time
	touched time.Time
}

// Principal is who is making a request.
type Principal struct {
	User  store.User
	Via   string // session, token, local
	Scope string // token scope: read or write ("" for sessions)
}

// Level is the highest access level this principal has.
func (p Principal) Level() int {
	// Tokens live in agents' environments, where they can leak. They never carry admin power
	// (keys, people, audit log, erase): that needs a signed-in session (F13.7).
	return p.levelAs(p.User.Role)
}

// levelAs is the access this principal has when its role is role: a token never carries admin
// power, and a read token only reads.
func (p Principal) levelAs(role string) int {
	l := roleLevel(role)
	if p.Via == "token" {
		l = min(l, LevelWrite)
		if p.Scope == "read" {
			l = min(l, LevelRead)
		}
	}
	return l
}

type ctxKey struct{}

// From returns the request's principal, if any (none in local mode).
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Actor names whoever made the request, for audit and history entries.
func Actor(ctx context.Context) string {
	if p, ok := From(ctx); ok {
		return p.User.Email
	}
	return "local"
}

// Start prepares server mode: when no account exists it creates the one-time setup code and
// returns it so the caller can log it.
func (s *Service) Start(ctx context.Context) (setupCode string, err error) {
	if s == nil || !s.Enabled {
		return "", nil
	}
	n, err := s.Store.CountUsers(ctx)
	if err != nil {
		return "", err
	}
	if n > 0 {
		return "", nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setupCode = SetupCode()
	return s.setupCode, nil
}

// ClientIP is the caller's address, taken from X-Forwarded-For only when the direct peer is a
// trusted proxy (docs/12 §5); otherwise forwarded headers could be forged.
func (s *Service) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s == nil || len(s.TrustedProxies) == 0 || !s.trusted(host) {
		return host
	}
	// All header lines: a proxy may append its own line after a client-sent one.
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if ip != "" && !s.trusted(ip) {
			return ip
		}
	}
	return host
}

func (s *Service) trusted(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range s.TrustedProxies {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

// requestHost is the host the browser used, for the same-origin check.
func (s *Service) requestHost(r *http.Request) string {
	if s != nil && len(s.TrustedProxies) > 0 {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if fh := r.Header.Get("X-Forwarded-Host"); fh != "" && s.trusted(host) {
			return fh
		}
	}
	return r.Host
}

func (s *Service) audit(r *http.Request, p *Principal, action, target, detail string) {
	e := store.AuditEntry{Action: action, Target: target, Detail: detail, IP: s.ClientIP(r)}
	if p != nil {
		e.UserID, e.Actor = p.User.ID, p.User.Email
	}
	if err := s.Store.Audit(r.Context(), e); err != nil && s.Log != nil {
		s.Log.Warn("denetim kaydı yazılamadı", "hata", err, "eylem", action)
	}
}

// Audit records an action done through another part of the server (issue state changes).
func (s *Service) Audit(r *http.Request, action, target, detail string) {
	if s == nil || !s.Enabled {
		return
	}
	var pp *Principal
	if p, ok := From(r.Context()); ok {
		pp = &p
	}
	s.audit(r, pp, action, target, detail)
}

// ---------------------------------------------------------------- identifying requests

// identify finds the principal from a bearer token or the session cookie.
func (s *Service) identify(r *http.Request) (Principal, bool) {
	ctx := r.Context()
	if h := r.Header.Get("Authorization"); h != "" {
		tok, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || !strings.HasPrefix(tok, PrefixToken) {
			return Principal{}, false
		}
		t, u, err := s.Store.TokenUser(ctx, Hash(strings.TrimSpace(tok)))
		if err != nil {
			return Principal{}, false
		}
		return Principal{User: u, Via: "token", Scope: t.Scope}, true
	}
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return Principal{}, false
	}
	u, err := s.Store.Session(ctx, Hash(c.Value), SessionIdle, SessionAbsolute)
	if err != nil {
		return Principal{}, false
	}
	return Principal{User: u, Via: "session"}, true
}

// sameOrigin guards cookie-authenticated changes against cross-site requests (CSRF). Browsers
// always send Origin on fetch POSTs; its host must be the one the panel is served from.
func (s *Service) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	_, rest, ok := strings.Cut(o, "://")
	return ok && strings.EqualFold(rest, s.requestHost(r))
}

// perProject reports whether roles are per project right now.
func (s *Service) perProject(ctx context.Context) bool {
	return s.ProjectRole != nil && (s.PerProject == nil || s.PerProject(ctx))
}

// projectScoped reports paths that act on one project (its issues, MCP tools, ingest keys,
// erasing data). Under per-project roles the sign-in check lets them through and the project
// check decides, so someone who only views the server can still work on their own project.
func projectScoped(p string) bool {
	return strings.HasPrefix(p, "/api/keys") || strings.HasPrefix(p, "/api/data/") ||
		strings.HasPrefix(p, "/api/issues/") || p == "/mcp" || strings.HasPrefix(p, "/mcp/")
}

// Need is the access level a request needs, including MCP write tools. ok=false: no login needed.
func Need(r *http.Request) (level int, ok bool) {
	level, ok = requiredLevel(r)
	if ok && (r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/")) && mcpCallsWriteTool(r) {
		level = LevelWrite
	}
	return level, ok
}

// requiredLevel decides what a request needs. ok=false: no login needed.
func requiredLevel(r *http.Request) (level int, ok bool) {
	p := r.URL.Path
	switch {
	case p == "/healthz", p == "/api/version", strings.HasPrefix(p, "/api/auth/"), strings.HasPrefix(p, "/v1/"),
		p == "/ingest/browser", strings.HasPrefix(p, "/ingest/browser/"), p == "/ingest/sourcemaps":
		return 0, false // public, or guarded by ingest keys
	case p == "/mcp" || strings.HasPrefix(p, "/mcp/"):
		return LevelRead, true // write tools are checked on the call itself
	case strings.HasPrefix(p, "/api/hooks/"):
		return LevelRead, true // hooks only read
	case strings.HasPrefix(p, "/api/keys"), strings.HasPrefix(p, "/api/audit"), strings.HasPrefix(p, "/api/users"),
		strings.HasPrefix(p, "/api/data/"):
		return LevelAdmin, true
	case strings.HasPrefix(p, "/api/tokens"):
		return LevelRead, true // everyone manages their own tokens
	case p == "/api/workspaces", strings.HasPrefix(p, "/api/workspaces/"), strings.HasPrefix(p, "/api/alerts/"):
		return LevelRead, true // their handlers check the role in the workspace
	case p == "/metrics":
		return LevelRead, true // Prometheus: scrape with a read-only token
	case strings.HasPrefix(p, "/api/"), p == "/readyz":
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			return LevelRead, true
		}
		return LevelWrite, true
	}
	return 0, false // panel files: the app itself asks /api/auth/state and shows the login
}

// mcpWriteTools change state; a read-only token or a viewer cannot call them.
var mcpWriteTools = map[string]bool{"mark_fix_attempted": true, "ignore_issue": true}

func mcpCallsWriteTool(r *http.Request) bool {
	if r.Method != http.MethodPost || r.Body == nil {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	r.Body = io.NopCloser(strings.NewReader(string(raw)))
	if err != nil {
		return true // unreadable: treat as a write so it is refused for read-only callers
	}
	// Read keys exactly as the MCP SDK does (case-sensitive). Struct decoding in encoding/json
	// matches field names case-insensitively, so {"name":"ignore_issue","Name":"list_issues"}
	// would look like a read here and run as a write there (security review, F13.7).
	var msgs []map[string]json.RawMessage
	if json.Unmarshal(raw, &msgs) != nil {
		var one map[string]json.RawMessage
		if json.Unmarshal(raw, &one) != nil {
			return true // not JSON the SDK would accept either; refuse for read-only callers
		}
		msgs = []map[string]json.RawMessage{one}
	}
	for _, m := range msgs {
		var method string
		_ = json.Unmarshal(m["method"], &method)
		if method != "tools/call" {
			continue
		}
		var params map[string]json.RawMessage
		var name string
		if json.Unmarshal(m["params"], &params) != nil || json.Unmarshal(params["name"], &name) != nil {
			return true
		}
		if mcpWriteTools[name] {
			return true
		}
	}
	return false
}

// localHost reports whether a Host header names this machine (DNS-rebinding guard).
func localHost(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1" || strings.HasSuffix(h, ".localhost")
}

// localOrigin reports whether a browser Origin is a page on this machine.
func localOrigin(origin string) bool {
	_, rest, ok := strings.Cut(origin, "://")
	return ok && localHost(rest)
}

// localGuard protects local mode, which has no accounts (F13.7). Browsers enforce the
// same-origin policy by host name, so a hostile site can point its own domain at 127.0.0.1
// (DNS rebinding) and read the API, or post a cross-site form to change state. Panel, API and
// MCP therefore answer only requests addressed to localhost, and changes only from local pages.
// Ingest stays open to any host name: apps in other containers send data by service name.
func (s *Service) localGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		ingest := strings.HasPrefix(p, "/v1/") || strings.HasPrefix(p, "/ingest/") || p == "/healthz"
		if !ingest && !localHost(r.Host) && !s.allowedHost(r.Host) {
			http.Error(w, "Lanthra yerel kipte yalnız localhost adresinden yanıt verir", http.StatusMisdirectedRequest)
			return
		}
		// Source map uploads write files and come from the CLI, so like the API they take no
		// changes from other sites; browser data and OTLP stay open to the app's own pages.
		if (!ingest || p == "/ingest/sourcemaps") && crossSiteChange(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"hata": "başka bir siteden gelen istek reddedildi", "code": "cross_site"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// crossSiteChange reports a state-changing request sent by a page of another site.
func crossSiteChange(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	o := r.Header.Get("Origin")
	return (o != "" && !localOrigin(o)) || r.Header.Get("Sec-Fetch-Site") == "cross-site"
}

func (s *Service) allowedHost(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	for _, a := range s.AllowedHosts {
		if strings.EqualFold(a, h) {
			return true
		}
	}
	return false
}

// Wrap guards next. In local mode it only passes requests through.
func (s *Service) Wrap(next http.Handler) http.Handler {
	if s == nil {
		return next
	}
	if !s.Enabled {
		return s.localGuard(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		need, ok := requiredLevel(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		p, found := s.identify(r)
		if !found {
			w.Header().Set("WWW-Authenticate", `Bearer realm="lanthra"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"hata": "giriş gerekli", "code": "login_required"})
			return
		}
		unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if p.Via == "session" && unsafe && !s.sameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"hata": "başka bir siteden gelen istek reddedildi", "code": "cross_site"})
			return
		}
		if (r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/")) && mcpCallsWriteTool(r) {
			need = LevelWrite
		}
		perProject := s.perProject(r.Context())
		if perProject && projectScoped(r.URL.Path) {
			need = LevelRead // ProjectLevel decides, per project
		}
		// Server-wide counters span every project: under per-project roles only the server's
		// admins read them, with a session or a (read) token, so Prometheus can still scrape.
		if perProject && r.URL.Path == "/metrics" && p.User.Role != RoleAdmin {
			need = LevelAdmin + 1
		}
		if p.Level() < need {
			writeJSON(w, http.StatusForbidden, map[string]string{"hata": "bu işlem için yetkin yok", "code": "forbidden"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

// ProjectLevel is the access the caller of r has to project: 0 when they may not see it. With
// server-wide roles (no ProjectRole) it is the caller's own level, and everything in local mode.
func (s *Service) ProjectLevel(r *http.Request, project string) int {
	if s == nil || !s.Enabled {
		return LevelAdmin
	}
	p, ok := From(r.Context())
	if !ok {
		return 0
	}
	if !s.perProject(r.Context()) {
		return p.Level()
	}
	return p.levelAs(s.ProjectRole(r.Context(), p.User, project))
}

// ---------------------------------------------------------------- ingest keys

// ErrNoKey and ErrBadKey are returned by IngestKey.
var (
	ErrNoKey  = errors.New("alım anahtarı gerekli (x-lanthra-key başlığı)")
	ErrBadKey = errors.New("alım anahtarı geçersiz ya da iptal edilmiş")
)

// IngestKey checks the key on an ingest request. kind is "secret" for OTLP and "public" for the
// browser endpoint; a secret key is also accepted on the browser endpoint (server-side senders),
// a public key never on OTLP. In local mode it returns ok=false, nil: no key needed.
func (s *Service) IngestKey(r *http.Request, kind string) (store.IngestKey, bool, error) {
	if s == nil || !s.Enabled {
		return store.IngestKey{}, false, nil
	}
	plain := strings.TrimSpace(r.Header.Get("X-Lanthra-Key"))
	if plain == "" && kind == "public" {
		// sendBeacon cannot set headers, so the browser puts the key in the path.
		plain = strings.TrimPrefix(r.URL.Path, "/ingest/browser/")
		if plain == r.URL.Path {
			plain = ""
		}
	}
	if plain == "" {
		return store.IngestKey{}, false, ErrNoKey
	}
	wantPrefix := PrefixSecret
	if kind == "public" && strings.HasPrefix(plain, PrefixPublic) {
		wantPrefix = PrefixPublic
	}
	if !strings.HasPrefix(plain, wantPrefix) {
		return store.IngestKey{}, false, ErrBadKey
	}
	h := Hash(plain)
	now := time.Now()
	s.mu.Lock()
	if s.keyCache == nil {
		s.keyCache = map[string]cachedKey{}
	}
	c, hit := s.keyCache[h]
	s.mu.Unlock()
	if !hit || now.Sub(c.fetched) > 30*time.Second {
		k, err := s.Store.IngestKeyByHash(r.Context(), h)
		if err != nil {
			// Misses are not cached: random keys from anyone must not grow memory (F13.7).
			return store.IngestKey{}, false, ErrBadKey
		}
		c = cachedKey{key: k, ok: true, fetched: now, touched: c.touched}
		s.mu.Lock()
		if len(s.keyCache) >= 1000 {
			s.keyCache = map[string]cachedKey{} // bounded; real keys refill on their next request
		}
		s.keyCache[h] = c
		s.mu.Unlock()
	}
	if !c.ok || (!c.key.EndsAt.IsZero() && !now.Before(c.key.EndsAt)) { // ends at EndsAt, not after it
		return store.IngestKey{}, false, ErrBadKey
	}
	expect := "secret"
	if wantPrefix == PrefixPublic {
		expect = "public"
	}
	if c.key.Kind != expect {
		return store.IngestKey{}, false, ErrBadKey
	}
	if now.Sub(c.touched) > time.Minute {
		s.Store.TouchIngestKey(r.Context(), c.key.ID)
		s.mu.Lock()
		c.touched = now
		s.keyCache[h] = c
		s.mu.Unlock()
	}
	return c.key, true, nil
}

// forgetKeys drops cached keys so a revoke takes effect at once.
func (s *Service) forgetKeys() {
	s.mu.Lock()
	s.keyCache = nil
	s.mu.Unlock()
}

// ---------------------------------------------------------------- login rate limit

func (s *Service) ipBlocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-ipWindow)
	var keep []time.Time
	for _, t := range s.ipFails[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if s.ipFails == nil {
		s.ipFails = map[string][]time.Time{}
	}
	s.ipFails[ip] = keep
	return len(keep) >= ipFailLimit
}

func (s *Service) ipFailed(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ipFails == nil {
		s.ipFails = map[string][]time.Time{}
	}
	if len(s.ipFails) > 10_000 { // drop quiet entries so the map cannot grow without end
		cut := time.Now().Add(-ipWindow)
		for k, ts := range s.ipFails {
			if len(ts) == 0 || ts[len(ts)-1].Before(cut) {
				delete(s.ipFails, k)
			}
		}
	}
	s.ipFails[ip] = append(s.ipFails[ip], time.Now())
}

// pairLocked: this caller failed lockAfter times for this account within the window.
func (s *Service) pairLocked(pair string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-lockFor)
	n := 0
	for _, t := range s.ipFails[pair] {
		if t.After(cut) {
			n++
		}
	}
	return n >= lockAfter
}

// pairKey is the lockout key: an account is locked per caller, so anyone who knows an e-mail
// address cannot lock its owner out from elsewhere (F13.7).
func pairKey(email, ip string) string { return "acct\x00" + strings.ToLower(email) + "\x00" + ip }

func (s *Service) checkSetupCode(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := strings.ToUpper(strings.ReplaceAll(s.setupCode, "-", ""))
	got := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

// SetupCode is the one-time first-admin code while no account exists, else "".
func (s *Service) SetupCode() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupCode
}

func (s *Service) clearSetupCode() {
	s.mu.Lock()
	s.setupCode = ""
	s.mu.Unlock()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
