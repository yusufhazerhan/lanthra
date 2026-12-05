package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Every project-scoped route asks CanAccess before it runs, and a hidden project looks like one
// that does not exist (docs/04 §15). A new route must be listed in Routes and marked Scoped,
// or added to the unscoped list below on purpose.
func TestEveryScopedRouteChecksAccess(t *testing.T) {
	a := &API{Project: "acik", Env: "yerel", CanAccess: func(_ *http.Request, p string) bool { return p != "gizli" }}
	mux := http.NewServeMux()
	a.Register(mux)

	var unscoped []string
	for _, rt := range a.Routes() {
		if !rt.Scoped {
			unscoped = append(unscoped, rt.Pattern)
			continue
		}
		method, path, _ := strings.Cut(rt.Pattern, " ")
		path = strings.NewReplacer("{agent}", "claude", "{event}", "session-start", "{id}", strings.Repeat("a", 32), "{n}", "1").Replace(path)
		req := httptest.NewRequest(method, path+"?project=gizli&env=yerel", strings.NewReader("{}"))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "project_not_found") {
			t.Errorf("%s with a hidden project: %d %s", rt.Pattern, w.Code, w.Body.String())
		}
	}
	want := []string{"GET /api/projects", "GET /metrics", "GET /healthz", "GET /readyz", "GET /api/version"}
	slices.Sort(unscoped)
	slices.Sort(want)
	if !slices.Equal(unscoped, want) {
		t.Errorf("unscoped routes = %v, want %v", unscoped, want)
	}
}

// With the server's default project hidden, a request without ?project= is refused too.
func TestDefaultProjectIsChecked(t *testing.T) {
	a := &API{Project: "gizli", Env: "yerel", CanAccess: func(_ *http.Request, p string) bool { return p != "gizli" }}
	mux := http.NewServeMux()
	a.Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/issues", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("default project hidden: %d", w.Code)
	}
}
