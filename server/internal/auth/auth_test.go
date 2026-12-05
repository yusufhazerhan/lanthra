package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

type env struct {
	t    *testing.T
	s    *Service
	mux  http.Handler
	code string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.OpenSQLite(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := &Service{Store: st, Enabled: true, DefaultEnv: "canli"}
	code, err := s.Start(context.Background())
	if err != nil || code == "" {
		t.Fatalf("setup code %q %v", code, err)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	return &env{t: t, s: s, mux: s.Wrap(mux), code: code}
}

type req struct {
	method, path, body, cookie, bearer, origin string
}

func (e *env) do(q req) *httptest.ResponseRecorder {
	r := httptest.NewRequest(q.method, "http://panel.example"+q.path, strings.NewReader(q.body))
	r.RemoteAddr = "203.0.113.7:5000"
	if q.cookie != "" {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: q.cookie})
	}
	if q.bearer != "" {
		r.Header.Set("Authorization", "Bearer "+q.bearer)
	}
	if q.origin != "" {
		r.Header.Set("Origin", q.origin)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return w
}

func cookieOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == CookieName {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				panic("session cookie flags wrong")
			}
			return c.Value
		}
	}
	return ""
}

const pw = "correct horse battery"

func (e *env) admin() string {
	w := e.do(req{method: "POST", path: "/api/auth/setup", body: `{"code":"` + e.code + `","email":"ayse@example.com","password":"` + pw + `"}`})
	if w.Code != 200 {
		e.t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	return cookieOf(w)
}

func TestSetupLoginAndGuard(t *testing.T) {
	e := newEnv(t)
	if w := e.do(req{method: "GET", path: "/api/issues"}); w.Code != 401 {
		t.Fatalf("anonymous API = %d, want 401", w.Code)
	}
	if w := e.do(req{method: "GET", path: "/healthz"}); w.Code != 200 {
		t.Fatalf("healthz = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/auth/setup", body: `{"code":"AAAA-BBBB-CCCC","email":"x@example.com","password":"` + pw + `"}`}); w.Code != 403 {
		t.Fatalf("wrong setup code = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/auth/setup", body: `{"code":"` + e.code + `","email":"x@example.com","password":"short"}`}); w.Code != 400 {
		t.Fatalf("weak password = %d", w.Code)
	}
	c := e.admin()
	if w := e.do(req{method: "POST", path: "/api/auth/setup", body: `{"code":"` + e.code + `","email":"y@example.com","password":"` + pw + `"}`}); w.Code != 403 {
		t.Fatalf("setup code reused = %d", w.Code)
	}
	if w := e.do(req{method: "GET", path: "/api/issues", cookie: c}); w.Code != 200 {
		t.Fatalf("session GET = %d", w.Code)
	}
	// Cookie + change without a same-site Origin: refused (CSRF).
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", cookie: c}); w.Code != 403 {
		t.Fatalf("POST without Origin = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", cookie: c, origin: "https://evil.example"}); w.Code != 403 {
		t.Fatalf("cross-site POST = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", cookie: c, origin: "https://panel.example"}); w.Code != 200 {
		t.Fatalf("same-site POST = %d %s", w.Code, w.Body)
	}
	// Login.
	if w := e.do(req{method: "POST", path: "/api/auth/login", body: `{"email":"ayse@example.com","password":"` + pw + `"}`}); w.Code != 200 || cookieOf(w) == "" {
		t.Fatalf("login = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/auth/logout", cookie: c, origin: "https://panel.example"}); w.Code != 200 {
		t.Fatalf("logout = %d", w.Code)
	}
	if w := e.do(req{method: "GET", path: "/api/issues", cookie: c}); w.Code != 401 {
		t.Fatalf("after logout = %d", w.Code)
	}
}

func TestLockoutAfterFailures(t *testing.T) {
	e := newEnv(t)
	e.admin()
	for i := 0; i < lockAfter; i++ {
		if w := e.do(req{method: "POST", path: "/api/auth/login", body: `{"email":"ayse@example.com","password":"wrong password!!"}`}); w.Code != 401 {
			t.Fatalf("attempt %d = %d", i, w.Code)
		}
	}
	if w := e.do(req{method: "POST", path: "/api/auth/login", body: `{"email":"ayse@example.com","password":"` + pw + `"}`}); w.Code != 429 {
		t.Fatalf("locked account with right password = %d, want 429", w.Code)
	}
	list, _ := e.s.Store.AuditLog(context.Background(), 50)
	fails := 0
	for _, a := range list {
		if a.Action == "giris.basarisiz" {
			fails++
		}
	}
	if fails != lockAfter+1 {
		t.Errorf("audited failures = %d", fails)
	}
}

func TestTokensScopeAndMCPWriteTools(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	mk := func(scope string) string {
		w := e.do(req{method: "POST", path: "/api/tokens", cookie: c, origin: "https://panel.example", body: `{"name":"agent","scope":"` + scope + `","days":30}`})
		var out struct{ Secret string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 200 || !strings.HasPrefix(out.Secret, PrefixToken) {
			t.Fatalf("token create = %d %s", w.Code, w.Body)
		}
		return out.Secret
	}
	read, write := mk("read"), mk("write")
	if w := e.do(req{method: "GET", path: "/api/issues", bearer: read}); w.Code != 200 {
		t.Fatalf("read token GET = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", bearer: read}); w.Code != 403 {
		t.Fatalf("read token POST = %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", bearer: write}); w.Code != 200 {
		t.Fatalf("write token POST (no Origin needed for bearer) = %d", w.Code)
	}
	callTool := func(tok, name string) int {
		return e.do(req{method: "POST", path: "/mcp", bearer: tok, body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":{}}}`}).Code
	}
	if code := callTool(read, "list_issues"); code != 200 {
		t.Errorf("read token, read tool = %d", code)
	}
	if code := callTool(read, "mark_fix_attempted"); code != 403 {
		t.Errorf("read token, write tool = %d", code)
	}
	if code := callTool(write, "ignore_issue"); code != 200 {
		t.Errorf("write token, write tool = %d", code)
	}
	if w := e.do(req{method: "GET", path: "/api/keys", bearer: read}); w.Code != 403 {
		t.Errorf("read token on admin endpoint = %d", w.Code)
	}
	if w := e.do(req{method: "GET", path: "/api/issues", bearer: "lth_pat_nonsense"}); w.Code != 401 {
		t.Errorf("unknown token = %d", w.Code)
	}
	// Revoked tokens stop working.
	toks, _ := e.s.Store.Tokens(context.Background(), 0)
	for _, tk := range toks {
		_ = e.s.Store.RevokeToken(context.Background(), tk.ID, 0)
	}
	if w := e.do(req{method: "GET", path: "/api/issues", bearer: read}); w.Code != 401 {
		t.Errorf("revoked token = %d", w.Code)
	}
}

func TestIngestKeys(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	mk := func(kind string) string {
		w := e.do(req{method: "POST", path: "/api/keys", cookie: c, origin: "https://panel.example", body: `{"kind":"` + kind + `","project":"dukkan"}`})
		var out struct {
			Secret string
			Key    store.IngestKey
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 200 || out.Key.Env != "canli" {
			t.Fatalf("key create = %d %s", w.Code, w.Body)
		}
		return out.Secret
	}
	pub, sec := mk("public"), mk("secret")
	check := func(kind, path, header string) error {
		r := httptest.NewRequest("POST", path, nil)
		if header != "" {
			r.Header.Set("X-Lanthra-Key", header)
		}
		_, _, err := e.s.IngestKey(r, kind)
		return err
	}
	if err := check("secret", "/v1/traces", sec); err != nil {
		t.Errorf("secret on OTLP: %v", err)
	}
	if err := check("secret", "/v1/traces", pub); err == nil {
		t.Error("public key accepted on OTLP")
	}
	if err := check("secret", "/v1/traces", ""); err != ErrNoKey {
		t.Errorf("no key: %v", err)
	}
	if err := check("public", "/ingest/browser/"+pub, ""); err != nil {
		t.Errorf("public key in path: %v", err)
	}
	if err := check("public", "/ingest/browser", sec); err != nil {
		t.Errorf("secret key on browser endpoint: %v", err)
	}
	if err := check("public", "/ingest/browser/lth_pub_fake", ""); err != ErrBadKey {
		t.Errorf("fake key: %v", err)
	}
	// Revoke now: refused at once (cache is dropped).
	keys, _ := e.s.Store.IngestKeys(context.Background())
	for _, k := range keys {
		if k.Kind == "secret" {
			w := e.do(req{method: "POST", path: "/api/keys/" + itoa(k.ID) + "/revoke", cookie: c, origin: "https://panel.example", body: `{"grace_hours":0}`})
			if w.Code != 200 {
				t.Fatalf("revoke = %d %s", w.Code, w.Body)
			}
		}
	}
	if err := check("secret", "/v1/traces", sec); err != ErrBadKey {
		t.Errorf("revoked key: %v", err)
	}
}

func TestLocalModeIsOpen(t *testing.T) {
	var s *Service
	h := s.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/issues/1/state", nil))
	if w.Code != 200 {
		t.Fatalf("local mode = %d", w.Code)
	}
	if _, ok, err := s.IngestKey(httptest.NewRequest("POST", "/v1/traces", nil), "secret"); ok || err != nil {
		t.Fatalf("local ingest key = %v %v", ok, err)
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword(pw)
	if err != nil || !strings.HasPrefix(h, "$argon2id$") {
		t.Fatal(h, err)
	}
	if !VerifyPassword(h, pw) || VerifyPassword(h, pw+"x") || VerifyPassword("", pw) {
		t.Fatal("verify")
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Security review findings (F13.7): each was exploitable before its fix.
func TestReviewFindings(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	mk := func(scope string) string {
		w := e.do(req{method: "POST", path: "/api/tokens", cookie: c, origin: "https://panel.example", body: `{"name":"a","scope":"` + scope + `"}`})
		var out struct{ Secret string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.Secret
	}
	read, write := mk("read"), mk("write")

	// MCP: a differently-cased duplicate key must not hide a write tool from the check.
	sneaky := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ignore_issue","Name":"list_issues","arguments":{}}}`
	if w := e.do(req{method: "POST", path: "/mcp", bearer: read, body: sneaky}); w.Code != 403 {
		t.Errorf("case trick let a read token call a write tool: %d", w.Code)
	}
	batch := `[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_issues"}},{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mark_fix_attempted"}}]`
	if w := e.do(req{method: "POST", path: "/mcp", bearer: read, body: batch}); w.Code != 403 {
		t.Errorf("batch hid a write tool: %d", w.Code)
	}

	// An admin's write token is not an admin credential.
	if w := e.do(req{method: "GET", path: "/api/keys", bearer: write}); w.Code != 403 {
		t.Errorf("admin write token reached admin endpoint: %d", w.Code)
	}
	if w := e.do(req{method: "POST", path: "/api/issues/1/state", bearer: write}); w.Code != 200 {
		t.Errorf("write token lost its write access: %d", w.Code)
	}

	// Lockout is per caller: failures from one address do not lock the owner out elsewhere.
	for i := 0; i < lockAfter; i++ {
		e.do(req{method: "POST", path: "/api/auth/login", body: `{"email":"ayse@example.com","password":"wrong password!!"}`})
	}
	r := httptest.NewRequest("POST", "http://panel.example/api/auth/login", strings.NewReader(`{"email":"ayse@example.com","password":"`+pw+`"}`))
	r.RemoteAddr = "198.51.100.9:4000"
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("owner locked out from another address: %d", w.Code)
	}
}

func TestLocalModeGuard(t *testing.T) {
	s := &Service{AllowedHosts: []string{"lanthra"}}
	h := s.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	call := func(method, host, path, origin string) int {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := call("GET", "localhost:4400", "/api/issues", ""); c != 200 {
		t.Errorf("localhost API = %d", c)
	}
	if c := call("GET", "evil.example:4400", "/api/issues", ""); c != http.StatusMisdirectedRequest {
		t.Errorf("rebound host read the API: %d", c)
	}
	if c := call("POST", "evil.example:4400", "/v1/traces", ""); c != 200 {
		t.Errorf("ingest by service name refused: %d", c)
	}
	if c := call("GET", "lanthra:4400", "/api/issues", ""); c != 200 {
		t.Errorf("allowed container host refused: %d", c)
	}
	if c := call("POST", "localhost:4400", "/api/data/erase", "https://evil.example"); c != 403 {
		t.Errorf("cross-site change accepted: %d", c)
	}
	if c := call("POST", "localhost:4400", "/api/issues/1/state", "http://localhost:4400"); c != 200 {
		t.Errorf("panel change refused: %d", c)
	}
	if c := call("POST", "127.0.0.1:4400", "/api/hooks/claude/user-prompt-submit", ""); c != 200 {
		t.Errorf("agent hook (no Origin) refused: %d", c)
	}
	// Source maps are written to disk and come only from the CLI, never from a web page: a
	// hostile site must not fill the disk or plant maps that end up in agent prompts.
	if c := call("POST", "127.0.0.1:4400", "/ingest/sourcemaps?release=r&path=a.js.map", "https://evil.example"); c != 403 {
		t.Errorf("cross-site source map upload accepted: %d", c)
	}
	if c := call("POST", "127.0.0.1:4400", "/ingest/sourcemaps?release=r&path=a.js.map", ""); c != 200 {
		t.Errorf("CLI source map upload (no Origin) refused: %d", c)
	}
	if c := call("POST", "evil.example:4400", "/ingest/browser", "https://evil.example"); c != 200 {
		t.Errorf("browser ingest from an app origin refused: %d", c)
	}
}

func TestOffboarding(t *testing.T) {
	e := newEnv(t)
	c := e.admin()
	w := e.do(req{method: "POST", path: "/api/users", cookie: c, origin: "https://panel.example",
		body: `{"email":"emre@example.com","role":"developer","password":"` + pw + `"}`})
	var out struct{ User store.User }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	login := e.do(req{method: "POST", path: "/api/auth/login", body: `{"email":"emre@example.com","password":"` + pw + `"}`})
	emre := cookieOf(login)
	if w := e.do(req{method: "GET", path: "/api/issues", cookie: emre}); w.Code != 200 {
		t.Fatalf("new person cannot read: %d", w.Code)
	}
	path := "/api/users/" + itoa(out.User.ID)
	if w := e.do(req{method: "PATCH", path: path, cookie: c, origin: "https://panel.example", body: `{"disabled":true}`}); w.Code != 200 {
		t.Fatalf("disable = %d %s", w.Code, w.Body)
	}
	if w := e.do(req{method: "GET", path: "/api/issues", cookie: emre}); w.Code != 401 {
		t.Errorf("disabled person still in: %d", w.Code)
	}
	if w := e.do(req{method: "PATCH", path: "/api/users/1", cookie: c, origin: "https://panel.example", body: `{"role":"viewer"}`}); w.Code != 409 {
		t.Errorf("admin changed own role: %d", w.Code)
	}
}
