// Server mode lets anyone read the version (doctor needs it before a login) but nothing else.
package auth

import "testing"

func TestVersionIsPublicInServerMode(t *testing.T) {
	e := newEnv(t)
	if w := e.do(req{method: "GET", path: "/api/version"}); w.Code != 200 {
		t.Fatalf("anonymous version = %d, want 200", w.Code)
	}
	if w := e.do(req{method: "GET", path: "/api/versions"}); w.Code != 401 {
		t.Fatalf("a look-alike path = %d, want 401", w.Code)
	}
}
