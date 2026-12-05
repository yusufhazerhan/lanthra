package symbolicate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStackFormats(t *testing.T) {
	v8 := `TypeError: Cannot read properties of null (reading 'trim')
    at GET (C:\app\.next\dev\server\chunks\x.js:91:210)
    at process.processTicksAndRejections (node:internal/process/task_queues:105:5)
    at async AppRouteRouteModule.renderToResponse (C:\app\node_modules\next\dist\x.js:5:25953)
    at http://localhost:3000/_next/static/chunks/a.js:49:25`
	f := ParseStack(v8)
	if len(f) != 4 || f[0].Function != "GET" || f[0].Line != 91 || f[0].Column != 210 ||
		f[2].Function != "AppRouteRouteModule.renderToResponse" || f[3].Function != "" || f[3].File != "http://localhost:3000/_next/static/chunks/a.js" {
		t.Fatalf("v8 = %+v", f)
	}
	gecko := "sepeteEkle@http://localhost:3000/_next/static/chunks/a.js:49:25\n@http://localhost:3000/b.js:1:2"
	g := ParseStack(gecko)
	if len(g) != 2 || g[0].Function != "sepeteEkle" || g[0].Line != 49 || g[1].Function != "" {
		t.Fatalf("gecko = %+v", g)
	}
}

// End to end on disk: compiled chunk + .map with a URL-encoded relative source (the shape
// seen in the F0.6 production build).
func TestResolveWithMapOnDisk(t *testing.T) {
	app := t.TempDir()
	chunks := filepath.Join(app, ".next", "server", "chunks")
	if err := os.MkdirAll(chunks, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(app, "app", "api", "urunler", "[id]", "route.ts")
	_ = os.MkdirAll(filepath.Dir(src), 0o755)
	_ = os.WriteFile(src, []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(chunks, "c.js"), []byte("x"), 0o644)
	// gen 1:1 → source 0, line 17 (0-based 16), col 53 (0-based 52), name "GET"
	m := `{"version":3,"sources":["../../../app/api/urunler/%5Bid%5D/route.ts"],"names":["GET"],"mappings":"AAgBoDA"}`
	_ = os.WriteFile(filepath.Join(chunks, "c.js.map"), []byte(m), 0o644)

	var r Resolver
	frames := []Frame{
		{Function: "n", File: filepath.Join(chunks, "c.js"), Line: 1, Column: 1},
		{Function: "x", File: "node:internal/process/task_queues", Line: 1, Column: 1},
	}
	out, status := r.Resolve(frames, Roots{AppRoot: app, RepoRoot: app})
	if status != "tam" {
		t.Fatalf("status = %s, frames %+v", status, out)
	}
	f := out[0]
	if !f.Resolved || !f.InApp || f.File != "app/api/urunler/[id]/route.ts" || f.Line != 17 || f.Column != 53 || f.Function != "GET" {
		t.Errorf("frame = %+v", f)
	}
	if out[1].InApp {
		t.Error("node: frame marked in-app")
	}
}

func TestBrowserURLMapsToDevStatic(t *testing.T) {
	app := t.TempDir()
	dir := filepath.Join(app, ".next", "dev", "static", "chunks")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a.js"), []byte("x"), 0o644)
	p, ok := localCompiledPath("http://localhost:3000/_next/static/chunks/a.js", app)
	if !ok || p != filepath.Join(dir, "a.js") {
		t.Fatalf("path = %q %v", p, ok)
	}
	if _, ok := localCompiledPath("https://cdn.example.com/x.js", app); ok {
		t.Error("foreign URL resolved")
	}
}

// Hermes, the React Native engine, writes "address at" before the bundle path.
func TestParseHermesStack(t *testing.T) {
	stack := `TypeError: Cannot read property 'fiyat' of null
    at UrunKarti (address at /data/app/index.android.bundle:1:182044)
    at anonymous (http://192.168.1.20:8081/index.bundle//&platform=ios&dev=true:1:9)`
	f := ParseStack(stack)
	if len(f) != 2 || f[0].Function != "UrunKarti" || f[0].File != "/data/app/index.android.bundle" || f[0].Column != 182044 ||
		f[1].File != "http://192.168.1.20:8081/index.bundle//&platform=ios&dev=true" {
		t.Fatalf("hermes = %+v", f)
	}
}
