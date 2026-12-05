// How code outside this repository builds on the server: its own identity provider
// and event listener plugged into lanthra.New, nothing forked (docs/04 §15).
package lanthra_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/lanthra"
)

// workspaceIdentity lets everyone in, but a guest ("X-Kim: misafir") may not see project "gizli".
// A real one would authenticate and look up workspace membership.
type workspaceIdentity struct{}

func (workspaceIdentity) Wrap(next http.Handler) http.Handler { return next }

func (workspaceIdentity) CanAccess(r *http.Request, project string) bool {
	return !(r.Header.Get("X-Kim") == "misafir" && project == "gizli")
}

// recorder keeps the events it is given.
type recorder struct {
	mu     sync.Mutex
	events []lanthra.Event
}

func (rec *recorder) IssueEvent(_ context.Context, e lanthra.Event) {
	rec.mu.Lock()
	rec.events = append(rec.events, e)
	rec.mu.Unlock()
}

func (rec *recorder) opened(project string) bool {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, e := range rec.events {
		// The listener gets Lanthra's plain title, never the app's own error text.
		if e.Kind == lanthra.EventOpened && e.Project == project && e.Issue == 1 &&
			e.Plain != "" && e.PlainTR != "" && e.Count >= 1 && !strings.Contains(e.Plain+e.PlainTR, "Cannot read") {
			return true
		}
	}
	return false
}

func TestExternalIdentityAndEvents(t *testing.T) {
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	t.Setenv("LANTHRA_PROJECT", "acik")
	cfg, err := lanthra.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := &recorder{}
	srv, err := lanthra.New(ctx, lanthra.Options{
		Config:   cfg,
		Identity: workspaceIdentity{},
		Events:   rec,
		Routes: func(mux *http.ServeMux) {
			mux.HandleFunc("GET /ext/ping", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "pong") })
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.Start(ctx)
	hs := httptest.NewServer(srv.Handler())
	defer func() {
		hs.Close()
		cancel()
		srv.Close()
	}()

	for i, project := range []string{"gizli", "acik"} {
		send(t, hs.URL, project, fmt.Sprintf("%032x", i+1))
	}

	// The owner sees the hidden project's data once it is stored and the engine has run.
	waitFor(t, func() bool { return rec.opened("gizli") && rec.opened("acik") })
	if code, body := get(t, hs.URL+"/api/issues?project=gizli", ""); code != 200 || !strings.Contains(body, `"numara":1`) {
		t.Fatalf("owner, hidden project: %d %s", code, body)
	}

	// The guest does not: API, MCP and the project list all agree.
	for _, path := range []string{"/api/issues", "/api/traces", "/api/flows", "/api/setup", "/api/issues/1"} {
		if code, _ := get(t, hs.URL+path+"?project=gizli", "misafir"); code != http.StatusNotFound {
			t.Errorf("guest %s?project=gizli: %d, want 404", path, code)
		}
	}
	if code, body := get(t, hs.URL+"/api/issues?project=acik", "misafir"); code != 200 || !strings.Contains(body, `"numara":1`) {
		t.Errorf("guest, open project: %d %s", code, body)
	}
	_, body := get(t, hs.URL+"/api/projects", "misafir")
	var list struct {
		Projects []struct{ Project string } `json:"projects"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Project != "acik" {
		t.Errorf("guest project list: %s", body)
	}
	if code := mcpInit(t, hs.URL+"/mcp?project=gizli", "misafir"); code != http.StatusNotFound {
		t.Errorf("guest MCP, hidden project: %d, want 404", code)
	}
	if code := mcpInit(t, hs.URL+"/mcp?project=acik", "misafir"); code != http.StatusOK {
		t.Errorf("guest MCP, open project: %d, want 200", code)
	}

	// A custom identity replaces the built-in account routes; extra routes are served.
	if code, _ := get(t, hs.URL+"/api/auth/state", ""); code == http.StatusOK {
		t.Errorf("/api/auth/state answered with a custom identity")
	}
	if code, body := get(t, hs.URL+"/ext/ping", ""); code != 200 || body != "pong" {
		t.Errorf("/ext/ping: %d %q", code, body)
	}
}

// send posts one failing server request for project as OTLP/JSON.
func send(t *testing.T, base, project, traceID string) {
	t.Helper()
	now := time.Now().UnixNano()
	body := fmt.Sprintf(`{"resourceSpans":[{"resource":{"attributes":[
		{"key":"service.name","value":{"stringValue":"api"}},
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
		project, traceID, now-5e6, now, now-1e6)
	resp, err := http.Post(base+"/v1/traces", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("ingest %s: %d", project, resp.StatusCode)
	}
}

func get(t *testing.T, url, who string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Host", "localhost")
	if who != "" {
		req.Header.Set("X-Kim", who)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func mcpInit(t *testing.T, url, who string) int {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Kim", who)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the engine")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
