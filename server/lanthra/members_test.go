// Per-project roles (Options.Members): two people in two "workspaces" try every project-scoped
// door of the other one (docs/04 §15).
package lanthra

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/auth"
)

// fixedMembers: alice is admin of "a", bob is viewer of "b" and developer of "b2".
type fixedMembers struct{}

func (fixedMembers) Role(_ context.Context, u User, project string) string {
	switch {
	case u.Email == "alice@example.com" && project == "a":
		return RoleAdmin
	case u.Email == "bob@example.com" && project == "b":
		return RoleViewer
	case u.Email == "bob@example.com" && project == "b2":
		return RoleDeveloper
	}
	return ""
}

func (m fixedMembers) Projects(_ context.Context, u User) []string {
	var out []string
	for _, p := range []string{"a", "b", "b2"} {
		if m.Role(context.Background(), u, p) != "" {
			out = append(out, p)
		}
	}
	return out
}

type caller struct {
	t      *testing.T
	base   string
	cookie string // session
	token  string // personal token
}

func (c caller) do(method, path, body string) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: c.cookie})
		req.Header.Set("Origin", c.base)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if strings.HasPrefix(path, "/mcp") {
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func newMembersServer(t *testing.T) (*Server, *httptest.Server, map[string]caller) {
	t.Helper()
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	t.Setenv("LANTHRA_MODE", "server")
	t.Setenv("LANTHRA_PROJECT", "sunucu")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	srv, err := New(ctx, Options{Config: cfg, Members: fixedMembers{}})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { hs.Close(); srv.Close() })

	callers := map[string]caller{}
	for _, who := range []string{"alice", "bob", "owner"} {
		role := RoleDeveloper // members' server-wide role
		if who == "owner" {
			role = RoleAdmin
		}
		u, err := srv.st.CreateUser(ctx, who+"@example.com", who, "x", role)
		if err != nil {
			t.Fatal(err)
		}
		session, hash, _ := auth.NewSecret("")
		if err := srv.st.CreateSession(ctx, hash, u.ID, "127.0.0.1"); err != nil {
			t.Fatal(err)
		}
		token, thash, display := auth.NewSecret(auth.PrefixToken)
		if _, err := srv.st.CreateToken(ctx, thash, display, u.ID, "ajan", "write", time.Time{}); err != nil {
			t.Fatal(err)
		}
		callers[who] = caller{t: t, base: hs.URL, cookie: session}
		callers[who+"-token"] = caller{t: t, base: hs.URL, token: token}
	}
	for _, p := range []string{"a", "b"} {
		_, hash, display := auth.NewSecret(auth.PrefixSecret)
		if _, err := srv.st.CreateIngestKey(ctx, hash, display, "secret", p, "canli", "sunucu"); err != nil {
			t.Fatal(err)
		}
	}
	return srv, hs, callers
}

func TestMembersIsolateProjects(t *testing.T) {
	_, _, c := newMembersServer(t)
	alice, bob, owner := c["alice"], c["bob"], c["owner"]

	// Every project-scoped read and write of "b" looks like a missing project to alice.
	for _, path := range []string{"/api/issues", "/api/issues/1", "/api/traces", "/api/flows", "/api/setup",
		"/api/envs", "/api/sourcemaps", "/api/issues/1/prompt"} {
		if code, body := alice.do("GET", path+"?project=b", ""); code != http.StatusNotFound || !strings.Contains(body, "project_not_found") {
			t.Errorf("alice GET %s?project=b: %d %s", path, code, body)
		}
	}
	for _, path := range []string{"/api/issues/1/state", "/api/issues/1/dispatch", "/api/data/erase", "/api/hooks/claude/session-start"} {
		if code, _ := alice.do("POST", path+"?project=b", "{}"); code != http.StatusNotFound {
			t.Errorf("alice POST %s?project=b: %d", path, code)
		}
	}
	if code, _ := c["alice-token"].do("POST", "/mcp?project=b", mcpInitBody); code != http.StatusNotFound {
		t.Errorf("alice MCP project b: %d", code)
	}
	if code, _ := c["alice-token"].do("POST", "/mcp?project=a", mcpInitBody); code != http.StatusOK {
		t.Errorf("alice MCP project a: %d", code)
	}
	// The server's default project is nobody's: no ?project= is refused too.
	if code, _ := alice.do("GET", "/api/issues", ""); code != http.StatusNotFound {
		t.Errorf("alice default project: %d", code)
	}

	// A viewer reads but does not act; a developer acts; neither erases.
	if code, _ := bob.do("GET", "/api/issues?project=b", ""); code != http.StatusOK {
		t.Errorf("bob reads b: %d", code)
	}
	if code, _ := bob.do("POST", "/api/issues/1/state?project=b", `{"state":"Yok sayıldı"}`); code != http.StatusForbidden {
		t.Errorf("viewer acts on b: %d", code)
	}
	if code, _ := c["bob-token"].do("POST", "/mcp?project=b", mcpCallBody("ignore_issue")); code != http.StatusForbidden {
		t.Errorf("viewer MCP write tool on b: %d", code)
	}
	if code, _ := c["bob-token"].do("POST", "/mcp?project=b2", mcpCallBody("ignore_issue")); code == http.StatusForbidden || code == http.StatusNotFound {
		t.Errorf("developer MCP write tool on b2: %d", code)
	}
	if code, _ := bob.do("POST", "/api/data/erase?project=b2", `{}`); code != http.StatusForbidden {
		t.Errorf("developer erases b2: %d", code)
	}

	// Ingest keys: each admin sees and manages only their own projects' keys.
	var keys struct {
		Keys []struct {
			ID      int64
			Project string
		}
	}
	_, body := alice.do("GET", "/api/keys", "")
	if err := json.Unmarshal([]byte(body), &keys); err != nil || len(keys.Keys) != 1 || keys.Keys[0].Project != "a" {
		t.Errorf("alice's keys: %s", body)
	}
	if code, _ := alice.do("POST", "/api/keys", `{"kind":"secret","project":"b"}`); code != http.StatusNotFound {
		t.Errorf("alice creates a key for b: %d", code)
	}
	if code, _ := bob.do("POST", "/api/keys", `{"kind":"secret","project":"b"}`); code != http.StatusForbidden {
		t.Errorf("viewer creates a key for b: %d", code)
	}
	if code, _ := c["alice-token"].do("POST", "/api/keys", `{"kind":"secret","project":"a"}`); code != http.StatusForbidden {
		t.Errorf("token creates a key: %d", code)
	}
	if code, _ := alice.do("POST", "/api/keys", `{"kind":"public","project":"a"}`); code != http.StatusOK {
		t.Errorf("alice creates a key for a: %d", code)
	}
	_, body = owner.do("GET", "/api/keys", "")
	if err := json.Unmarshal([]byte(body), &keys); err != nil || len(keys.Keys) != 0 {
		t.Errorf("owner without membership sees keys: %s", body)
	}
	_, body = bob.do("GET", "/api/keys", "")
	if err := json.Unmarshal([]byte(body), &keys); err != nil || len(keys.Keys) != 0 {
		t.Errorf("viewer sees keys: %s", body)
	}
	// alice cannot revoke b's key (id 2), whose id she can guess.
	if code, _ := alice.do("POST", "/api/keys/2/revoke", `{}`); code != http.StatusNotFound {
		t.Errorf("alice revokes b's key: %d", code)
	}

	// The project list holds only one's own projects, with one's role, even without data.
	_, body = alice.do("GET", "/api/projects", "")
	var list struct {
		Default  string
		Projects []struct{ Project, Role string }
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || list.Default != "" || len(list.Projects) != 1 ||
		list.Projects[0].Project != "a" || list.Projects[0].Role != RoleAdmin {
		t.Errorf("alice's projects: %s", body)
	}

	// Server-wide things stay with the server admin.
	for _, path := range []string{"/api/users", "/api/audit", "/metrics"} {
		if code, _ := alice.do("GET", path, ""); code != http.StatusForbidden {
			t.Errorf("member GET %s: %d", path, code)
		}
		if code, _ := owner.do("GET", path, ""); code != http.StatusOK {
			t.Errorf("owner GET %s: %d", path, code)
		}
	}
	// Prometheus scrapes with the server admin's read token; a member's token gets nothing.
	if code, _ := c["owner-token"].do("GET", "/metrics", ""); code != http.StatusOK {
		t.Errorf("owner token /metrics: %d", code)
	}
	if code, _ := c["alice-token"].do("GET", "/metrics", ""); code != http.StatusForbidden {
		t.Errorf("member token /metrics: %d", code)
	}
	// Signed-out callers get nothing.
	if code, _ := (caller{t: t, base: alice.base}).do("GET", "/api/issues?project=a", ""); code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", code)
	}
}

func TestMembersNeedsServerMode(t *testing.T) {
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(context.Background(), Options{Config: cfg, Members: fixedMembers{}}); err == nil {
		t.Error("Members in local mode was accepted")
	}
}

const mcpInitBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`

func mcpCallBody(tool string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + tool + `","arguments":{"issue":1,"reason":"x"}}}`
}

// Extra panel links reach signed-in people; Audit records the caller of the request.
func TestLinksAndAudit(t *testing.T) {
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	t.Setenv("LANTHRA_MODE", "server")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	srv, err = New(context.Background(), Options{
		Config: cfg,
		Links:  []Link{{Href: "/team/", Label: "Workspace", LabelTR: "Çalışma alanı"}},
		Routes: func(mux *http.ServeMux) {
			mux.HandleFunc("POST /api/ek/islem", func(w http.ResponseWriter, r *http.Request) {
				srv.Audit(r, "ek.islem", "hedef", "ayrinti")
			})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	defer func() { hs.Close(); srv.Close() }()
	ctx := context.Background()
	u, _ := srv.st.CreateUser(ctx, "sahip@example.com", "", "x", RoleAdmin)
	session, hash, _ := auth.NewSecret("")
	_ = srv.st.CreateSession(ctx, hash, u.ID, "127.0.0.1")
	in := caller{t: t, base: hs.URL, cookie: session}
	out := caller{t: t, base: hs.URL}

	if _, body := in.do("GET", "/api/auth/state", ""); !strings.Contains(body, `"href":"/team/"`) {
		t.Errorf("signed in, state: %s", body)
	}
	if _, body := out.do("GET", "/api/auth/state", ""); strings.Contains(body, "/team/") {
		t.Errorf("signed out, state: %s", body)
	}
	if code, _ := in.do("POST", "/api/ek/islem", "{}"); code != http.StatusOK {
		t.Fatalf("extra route: %d", code)
	}
	if _, body := in.do("GET", "/api/audit", ""); !strings.Contains(body, `"action":"ek.islem"`) || !strings.Contains(body, "sahip@example.com") {
		t.Errorf("audit log: %s", body)
	}
}
