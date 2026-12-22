// Test harness: a whole server in server mode on httptest, driven only through HTTP as a browser,
// an agent and an app would drive it.
package lanthra

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type harness struct {
	t   *testing.T
	srv *Server
	hs  *httptest.Server
}

func newHarness(t *testing.T, env map[string]string) *harness {
	t.Helper()
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	t.Setenv("LANTHRA_MODE", "server")
	t.Setenv("LANTHRA_PROJECT", "sunucu")
	for k, v := range env {
		t.Setenv(k, v)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv, err := New(ctx, Options{Config: cfg, alertBackoff: []time.Duration{50 * time.Millisecond}})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	srv.Start(ctx)
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		hs.Close()
		cancel()
		srv.Close()
	})
	return &harness{t: t, srv: srv, hs: hs}
}

// client is one browser (session cookie) or one agent (bearer token).
type client struct {
	h     *harness
	http  *http.Client
	token string
}

func (h *harness) browser() *client {
	jar, _ := cookiejar.New(nil)
	return &client{h: h, http: &http.Client{Jar: jar, Transport: insecureCookies{}}}
}

// insecureCookies lets the jar keep Secure cookies over the test server's plain HTTP.
type insecureCookies struct{}

func (insecureCookies) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err == nil {
		for i, c := range resp.Header.Values("Set-Cookie") {
			resp.Header["Set-Cookie"][i] = strings.Replace(c, "; Secure", "", 1)
		}
	}
	return resp, err
}

func (h *harness) agent(token string) *client {
	return &client{h: h, http: http.DefaultClient, token: token}
}

// do sends body (nil, a JSON string or a value to encode) and returns the status and the answer.
func (c *client) do(method, path string, body any) (int, string) {
	c.h.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		r = strings.NewReader(string(raw))
	}
	req, _ := http.NewRequest(method, c.h.hs.URL+path, r)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.h.hs.URL) // what a browser sends from the panel
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if strings.HasPrefix(path, "/mcp") {
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

// want fails the test unless the request answers code.
func (c *client) want(code int, method, path string, body any) {
	c.h.t.Helper()
	if got, out := c.do(method, path, body); got != code {
		c.h.t.Errorf("%s %s: %d %s, want %d", method, path, got, out, code)
	}
}

// must fails the test unless the request answers 200, and decodes the answer into v.
func (c *client) must(method, path string, body, v any) {
	c.h.t.Helper()
	code, out := c.do(method, path, body)
	if code != http.StatusOK {
		c.h.t.Fatalf("%s %s: %d %s", method, path, code, out)
	}
	if v != nil {
		if err := json.Unmarshal([]byte(out), v); err != nil {
			c.h.t.Fatalf("%s %s: %v in %s", method, path, err, out)
		}
	}
}

// owner creates the first admin with the setup code and returns its browser.
func (h *harness) owner() *client {
	h.t.Helper()
	c := h.browser()
	c.must("POST", "/api/auth/setup", map[string]string{
		"code": h.srv.SetupCode(), "email": "sahip@lanthra.test", "name": "Sahip", "password": "sahip-parolasi-uzun",
	}, nil)
	return c
}

// person creates an account with a server-wide role (as the owner) and signs in as it.
func (h *harness) person(owner *client, email, role string) *client {
	h.t.Helper()
	pw := "parola-" + strings.Repeat("x", 12)
	owner.must("POST", "/api/users", map[string]string{"email": email, "name": email, "role": role, "password": pw}, nil)
	c := h.browser()
	c.must("POST", "/api/auth/login", map[string]string{"email": email, "password": pw}, nil)
	return c
}

// newToken makes a personal write token for c.
func (c *client) newToken() string {
	var out struct{ Secret string }
	c.must("POST", "/api/tokens", map[string]any{"name": "ajan", "scope": "write"}, &out)
	return out.Secret
}

// key makes a secret ingest key for project.
func (c *client) key(project string) string {
	var out struct{ Secret string }
	c.must("POST", "/api/keys", map[string]string{"kind": "secret", "project": project, "env": "canli"}, &out)
	return out.Secret
}

// workspace opens a workspace with one project and returns its API path.
func (c *client) workspace(name, project string) string {
	var out struct{ Workspace struct{ ID int64 } }
	c.must("POST", "/api/workspaces", map[string]string{"name": name}, &out)
	path := "/api/workspaces/" + strconv.FormatInt(out.Workspace.ID, 10)
	c.must("POST", path+"/projects", map[string]string{"project": project}, nil)
	return path
}

func (c *client) addMember(workspace, email, role string) {
	c.must("POST", workspace+"/members", map[string]string{"email": email, "role": role}, nil)
}

// sendError posts one failing server request as OTLP/JSON with key; claimProject is what the
// payload says its project is (a key decides regardless).
func (h *harness) sendError(key, claimProject, traceID, release string) {
	h.t.Helper()
	now := time.Now().UnixNano()
	body := fmt.Sprintf(`{"resourceSpans":[{"resource":{"attributes":[
		{"key":"service.name","value":{"stringValue":"api"}},
		{"key":"lanthra.release","value":{"stringValue":%q}},
		{"key":"lanthra.project","value":{"stringValue":%q}}]},
	"scopeSpans":[{"spans":[{"traceId":%q,"spanId":"00000000000000a1","name":"GET /api/urunler/[id]","kind":2,
		"startTimeUnixNano":"%d","endTimeUnixNano":"%d",
		"attributes":[{"key":"http.request.method","value":{"stringValue":"GET"}},
			{"key":"http.route","value":{"stringValue":"/api/urunler/[id]"}},
			{"key":"http.response.status_code","value":{"intValue":"500"}}],
		"status":{"code":2,"message":"boom"},
		"events":[{"name":"exception","timeUnixNano":"%d","attributes":[
			{"key":"exception.type","value":{"stringValue":"TypeError"}},
			{"key":"exception.message","value":{"stringValue":"Cannot read properties of null"}}]}]}]}]}]}`,
		release, claimProject, traceID, now-5e6, now, now-1e6)
	req, _ := http.NewRequest("POST", h.hs.URL+"/v1/traces", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Lanthra-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		h.t.Fatalf("ingest: %d %s", resp.StatusCode, b)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
