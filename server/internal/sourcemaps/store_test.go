package sourcemaps

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// gen 1:1 → app/api/urunler/[id]/route.ts line 17 col 53, name GET
const testMap = `{"version":3,"sources":["turbopack:///[project]/app/api/urunler/%5Bid%5D/route.ts"],"names":["GET"],"mappings":"AAgBoDA"}`

func TestKey(t *testing.T) {
	cases := map[string]string{
		"https://shop.example/_next/static/chunks/abc.js":     "static/chunks/abc.js",
		"https://shop.example/_next/static/chunks/abc.js?v=1": "static/chunks/abc.js",
		"file:///app/.next/server/chunks/ssr/x.js":            "server/chunks/ssr/x.js",
		`C:\srv\app\.next\server\app\page.js`:                 "server/app/page.js",
		"http://localhost:3000/_next/dev/static/chunks/x.js":  "static/chunks/x.js",
		"node:internal/process":                               "",
		"/data/app/com.dukkan/index.android.bundle":           "index.android.bundle",
		"/var/containers/Bundle/App.app/main.jsbundle":        "main.jsbundle",
		"http://192.168.1.20:8081/index.bundle":               "",
	}
	for in, want := range cases {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveRejectsEscapes(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for _, bad := range []string{"../x.js.map", "a/../../x.js.map", "x.js", "C:/x.js.map", ""} {
		if err := s.Save("p", "r1", bad, []byte("{}")); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := s.Save("../p", "r1", "x.js.map", nil); err == nil {
		t.Error("accepted a project name with ..")
	}
}

func TestFindPrefersReleaseThenNewest(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Save("p", "old", "static/chunks/a.js.map", []byte("old")))
	if err := s.Save("p", "old", "static/chunks/a.js.map", []byte("poison")); !errors.Is(err, ErrExists) {
		t.Errorf("second upload to the same release: %v", err)
	}
	must(s.Save("p", "new", "static/chunks/a.js.map", []byte("new")))
	read := func(path string) string { b, _ := os.ReadFile(path); return string(b) }
	if p, ok := s.Find("p", "old", "https://x/_next/static/chunks/a.js"); !ok || read(p) != "old" {
		t.Errorf("release match: %q %v", p, ok)
	}
	if p, ok := s.Find("p", "unknown", "https://x/_next/static/chunks/a.js"); !ok || read(p) != "new" {
		t.Errorf("newest fallback: %q %v", p, ok)
	}
	if _, ok := s.Find("other", "", "https://x/_next/static/chunks/a.js"); ok {
		t.Error("found another project's map")
	}
}

func TestPruneKeepsNewestReleases(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for i := 0; i < KeepReleases+3; i++ {
		if err := s.Save("p", fmt.Sprintf("r%03d", i), "a.js.map", []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	rs, _ := s.Releases("p")
	if len(rs) != KeepReleases {
		t.Fatalf("releases = %d, want %d", len(rs), KeepReleases)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "p", "r000")); !os.IsNotExist(err) {
		t.Error("oldest release not pruned")
	}
}

// A minified production frame from another machine resolves through an uploaded map.
func TestResolverUsesUploadedMap(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	if err := s.Save("dukkan", "abc123", "server/chunks/c.js.map", []byte(testMap)); err != nil {
		t.Fatal(err)
	}
	r := symbolicate.Resolver{Uploads: s}
	out, status := r.Resolve([]symbolicate.Frame{{Function: "n", File: "/var/task/.next/server/chunks/c.js", Line: 1, Column: 1}},
		symbolicate.Roots{Project: "dukkan", Release: "abc123"})
	f := out[0]
	if status != "tam" || f.File != "app/api/urunler/[id]/route.ts" || f.Line != 17 || f.Function != "GET" || !f.InApp {
		t.Errorf("status %s frame %+v", status, f)
	}
}
