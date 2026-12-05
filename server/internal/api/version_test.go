// GET /api/version names the project only in local mode, where it is not exposed.
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionHidesScopeInServerMode(t *testing.T) {
	for _, server := range []bool{false, true} {
		a := &API{Project: "dukkan", Env: "gelistirme", SchemaVersion: 7, ServerMode: server}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/version", a.version)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/version", nil))
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		_, named := got["proje"]
		if named == server || got["surum"] == nil {
			t.Fatalf("server=%v: %v", server, got)
		}
	}
}
