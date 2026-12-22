// The built-in workspaces: a server without them works as before; with them every door of another
// workspace (API, MCP, agent hooks, ingest keys, project list) looks like nothing is there.
package lanthra

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWithoutWorkspacesEveryoneSeesEveryProject(t *testing.T) {
	h := newHarness(t, nil)
	owner := h.owner()
	ali := h.person(owner, "ali@ornek.test", "viewer")
	h.sendError(owner.key("web"), "web", strings.Repeat("a", 32), "v1")
	waitFor(t, "the project", func() bool {
		_, body := ali.do("GET", "/api/projects", nil)
		return strings.Contains(body, `"web"`)
	})
	ali.want(200, "GET", "/api/issues?project=web&env=canli", nil)
	ali.want(200, "GET", "/metrics", nil)
	ali.want(403, "GET", "/api/keys", nil)
	ali.want(403, "POST", "/api/issues/1/state?project=web&env=canli", `{"state":"Yok sayıldı"}`)
	if _, body := ali.do("GET", "/api/projects", nil); strings.Contains(body, `"role"`) {
		t.Errorf("roles look per project: %s", body)
	}
}

func TestWorkspacesIsolateProjects(t *testing.T) {
	h := newHarness(t, nil)
	owner := h.owner()
	// Server-wide viewers: what they may do in a workspace comes from their role there.
	ayse := h.person(owner, "ayse@dukkan.test", "viewer")
	can := h.person(owner, "can@kirtasiye.test", "viewer")
	none := h.person(owner, "misafir@ornek.test", "developer")
	dukkan := owner.workspace("Küçük Dükkân", "dukkan-web")
	kirtasiye := owner.workspace("Kırtasiye", "kirtasiye-api")
	owner.addMember(dukkan, "Ayse@Dukkan.test", "admin")
	owner.addMember(kirtasiye, "can@kirtasiye.test", "developer")
	owner.want(409, "POST", kirtasiye+"/projects", `{"project":"dukkan-web"}`)

	// can's app claims to be ayşe's project; its key decides.
	h.sendError(ayse.key("dukkan-web"), "dukkan-web", strings.Repeat("a", 32), "v1")
	h.sendError(owner.key("kirtasiye-api"), "dukkan-web", strings.Repeat("b", 32), "v1")
	issues := func(c *client, project string) int {
		var out struct{ Sorunlar []struct{ Numara int } }
		code, body := c.do("GET", "/api/issues?project="+project+"&env=canli", nil)
		if code != http.StatusOK {
			return -code
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		return len(out.Sorunlar)
	}
	waitFor(t, "both issues", func() bool { return issues(ayse, "dukkan-web") == 1 && issues(can, "kirtasiye-api") == 1 })
	if _, body := ayse.do("GET", "/api/traces?project=dukkan-web&env=canli", nil); strings.Contains(body, strings.Repeat("b", 32)) || !strings.Contains(body, strings.Repeat("a", 32)) {
		t.Errorf("ayşe's traces: %s", body)
	}

	for _, c := range []struct {
		who   *client
		other string
	}{{ayse, "kirtasiye-api"}, {can, "dukkan-web"}, {none, "dukkan-web"}, {ayse, "sunucu"}} {
		q := "?project=" + c.other + "&env=canli"
		for _, path := range []string{"/api/issues", "/api/issues/1", "/api/issues/1/prompt", "/api/traces",
			"/api/traces/" + strings.Repeat("b", 32), "/api/flows", "/api/setup", "/api/envs", "/api/sourcemaps"} {
			if code, body := c.who.do("GET", path+q, nil); code != http.StatusNotFound || !strings.Contains(body, "project_not_found") {
				t.Errorf("GET %s%s: %d %s", path, q, code, body)
			}
		}
		for _, path := range []string{"/api/issues/1/state", "/api/issues/1/dispatch", "/api/data/erase", "/api/hooks/claude/session-start"} {
			c.who.want(404, "POST", path+q, `{"via":"kopya","state":"Yok sayıldı"}`)
		}
		c.who.want(404, "POST", "/api/keys", `{"kind":"secret","project":"`+c.other+`"}`)
	}

	// The project and key lists hold only one's own.
	var projects struct {
		Default  string
		Projects []struct{ Project, Role string }
	}
	ayse.must("GET", "/api/projects", nil, &projects)
	if projects.Default != "" || len(projects.Projects) != 1 || projects.Projects[0].Project != "dukkan-web" || projects.Projects[0].Role != "admin" {
		t.Errorf("ayşe's projects: %+v", projects)
	}
	var keys struct{ Keys []struct{ Project string } }
	ayse.must("GET", "/api/keys", nil, &keys)
	if len(keys.Keys) != 1 || keys.Keys[0].Project != "dukkan-web" {
		t.Errorf("ayşe's keys: %+v", keys)
	}
	ayse.want(403, "GET", "/metrics", nil)

	// MCP and hooks with an agent token: only one's own project answers.
	agent := h.agent(ayse.newToken())
	agent.want(404, "POST", "/mcp?project=kirtasiye-api&env=canli", mcpInitBody)
	agent.want(200, "POST", "/mcp?project=dukkan-web&env=canli", mcpInitBody)
	agent.want(404, "POST", "/api/hooks/claude/session-start?project=kirtasiye-api", `{}`)

	// Roles in the workspace decide: a developer acts but makes no keys, a viewer only looks.
	can.want(200, "POST", "/api/issues/1/dispatch?project=kirtasiye-api&env=canli", `{"via":"kopya"}`)
	can.want(403, "POST", "/api/keys", `{"kind":"secret","project":"kirtasiye-api"}`)
	owner.addMember(kirtasiye, "can@kirtasiye.test", "viewer")
	can.want(403, "POST", "/api/issues/1/state?project=kirtasiye-api&env=canli", `{"state":"Yok sayıldı"}`)
	can.want(200, "GET", "/api/issues?project=kirtasiye-api&env=canli", nil)

	// A server admin sees everything, also what is in no workspace.
	owner.want(200, "GET", "/api/issues?project=dukkan-web&env=canli", nil)
	owner.want(200, "GET", "/api/issues", nil)
	owner.must("GET", "/api/projects", nil, &projects)
	if len(projects.Projects) != 3 {
		t.Errorf("owner's projects: %+v", projects)
	}

	// Access ends at once.
	owner.must("DELETE", dukkan+"/members/ayse@dukkan.test", nil, nil)
	ayse.want(404, "GET", "/api/issues?project=dukkan-web&env=canli", nil)
	owner.must("DELETE", kirtasiye+"/projects/kirtasiye-api", nil, nil)
	can.want(404, "GET", "/api/issues?project=kirtasiye-api&env=canli", nil)

	// Without workspaces it is a server for one team again.
	owner.must("DELETE", dukkan, nil, nil)
	ayse.want(404, "GET", "/api/issues?project=dukkan-web&env=canli", nil)
	owner.must("DELETE", kirtasiye, nil, nil)
	ayse.want(200, "GET", "/api/issues?project=dukkan-web&env=canli", nil)
}

func TestOnlyServerAdminsManageWorkspaces(t *testing.T) {
	h := newHarness(t, nil)
	owner := h.owner()
	dukkan := owner.workspace("Dükkân", "dukkan-web")
	for _, c := range []struct {
		path, body string
		want       int
	}{
		{"/api/workspaces", `{"name":"DüKKÂN"}`, 200}, // SQLite folds only ASCII; a different name
		{"/api/workspaces", `{"name":"Dükkân"}`, 409},
		{"/api/workspaces", `{"name":"  "}`, 400},
		{dukkan + "/projects", `{"project":"dukkan-web"}`, 409},
		{dukkan + "/projects", `{"project":"Kötü Ad"}`, 400},
		{"/api/workspaces/999/projects", `{"project":"baska"}`, 404},
		{dukkan + "/members", `{"email":"ayse@dukkan.test","role":"sahip"}`, 400},
		{dukkan + "/members", `{"email":"ayşe","role":"admin"}`, 400},
	} {
		owner.want(c.want, "POST", c.path, c.body)
	}
	owner.want(404, "DELETE", dukkan+"/members/kimse@ornek.test", nil)

	ayse := h.person(owner, "ayse@dukkan.test", "developer")
	ali := h.person(owner, "ali@dukkan.test", "viewer")
	owner.addMember(dukkan, "ayse@dukkan.test", "admin")
	owner.addMember(dukkan, "ali@dukkan.test", "viewer")

	type answer struct {
		Workspaces []struct {
			Name, Role string
			Projects   []string
			Members    []struct{ Email string }
		}
	}
	var got answer
	ayse.must("GET", "/api/workspaces", nil, &got)
	if len(got.Workspaces) != 1 || got.Workspaces[0].Role != "admin" || len(got.Workspaces[0].Projects) != 1 || len(got.Workspaces[0].Members) != 2 {
		t.Errorf("ayşe's workspaces: %+v", got)
	}
	got = answer{}
	ali.must("GET", "/api/workspaces", nil, &got)
	if len(got.Workspaces) != 1 || len(got.Workspaces[0].Members) != 0 {
		t.Errorf("a viewer sees who else is in it: %+v", got)
	}

	// Nobody else manages workspaces: members, the owner's own agent token, a signed-out caller.
	for _, c := range []struct {
		who  *client
		want int
	}{{ayse, 403}, {ali, 403}, {h.agent(owner.newToken()), 403}, {h.browser(), 401}} {
		c.who.want(c.want, "POST", "/api/workspaces", `{"name":"x"}`)
		c.who.want(c.want, "POST", dukkan+"/members", `{"email":"x@x.test","role":"admin"}`)
		c.who.want(c.want, "DELETE", dukkan, nil)
	}
	h.agent(owner.newToken()).want(403, "GET", "/api/workspaces", nil)
	h.browser().want(401, "GET", "/api/workspaces", nil)

	owner.must("DELETE", dukkan+"/members/ali@dukkan.test", nil, nil)
	owner.must("DELETE", dukkan, nil, nil)
	_, audit := owner.do("GET", "/api/audit", nil)
	for _, action := range []string{"acildi", "proje_eklendi", "uye_atandi", "uye_cikarildi", "silindi"} {
		if !strings.Contains(audit, "calisma_alani."+action) {
			t.Errorf("audit log lacks %s", action)
		}
	}
}

// A program with its own Members or Identity keeps its own access rules: no built-in workspaces.
func TestMembersReplaceWorkspaces(t *testing.T) {
	srv, _, c := newMembersServer(t)
	if srv.access != nil || srv.alerts != nil {
		t.Error("built-in workspaces are on next to Options.Members")
	}
	if code, body := c["owner"].do("GET", "/api/workspaces", ""); code != http.StatusNotFound {
		t.Errorf("/api/workspaces: %d %s", code, body)
	}
}
