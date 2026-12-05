// Route template spelling at ingest (docs/04 §4.3).
package normalize

import "testing"

// Seen on a real ASP.NET Core app : controller routes without a leading slash next to
// group routes with one, and constraints in the template.
func TestServerRouteASPNET(t *testing.T) {
	cases := map[string]string{
		"api/Tenants/{id:guid}":   "/api/Tenants/{id}",
		"/api/Users/{id}":         "/api/Users/{id}",
		"api/files/{*path}":       "/api/files/{path*}",
		"/orders/{id:int:min(1)}": "/orders/{id}",
		"/orders/{id?}":           "/orders/{id}",
		"/users/[userId]":         "/users/[userId]",
		"/tasks/:id":              "/tasks/:id",
		"?":                       "?",
		"":                        "",
	}
	for in, want := range cases {
		if got := serverRoute(in); got != want {
			t.Errorf("serverRoute(%q) = %q, want %q", in, got, want)
		}
	}
}
