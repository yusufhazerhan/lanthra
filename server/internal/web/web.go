// Package web serves the panel (F4): the SvelteKit static build embedded in the binary.
// Unknown paths get index.html so the single-page app can route them. LANTHRA_UI_DIR serves
// a build from disk instead (UI development without rebuilding the server).
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the panel.
func Handler() http.Handler {
	var root fs.FS
	if dir := os.Getenv("LANTHRA_UI_DIR"); dir != "" {
		root = os.DirFS(dir)
	} else {
		sub, _ := fs.Sub(dist, "dist")
		root = sub
	}
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "yalnız GET", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if f, err := root.Open(p); err == nil {
			st, _ := f.Stat()
			f.Close()
			if st != nil && !st.IsDir() {
				if strings.HasPrefix(p, "_app/immutable/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback: /issues/12 and friends are screens, not files.
		w.Header().Set("Cache-Control", "no-cache")
		if _, err := fs.Stat(root, "index.html"); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(notBuilt))
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

// notBuilt is shown by a server built from this repository: the panel ships only inside the
// released binaries.
const notBuilt = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Lanthra</title></head>
<body style="font-family: system-ui, sans-serif; padding: 32px">
<h1>Lanthra</h1>
<p>This server was built from source, which does not include the panel. The released server
(<code>npx lanthra dev</code> or the Docker image) has it.
The API works: <a href="/api/issues">/api/issues</a>, <a href="/api/flows">/api/flows</a>.</p></body></html>`
