package symbolicate

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Frame is one stack frame. File/Line/Column hold the best known location: the original
// source when resolved, otherwise the raw compiled position.
type Frame struct {
	Function string `json:"function,omitempty"`
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	InApp    bool   `json:"in_app"`
	Resolved bool   `json:"resolved"`
	Raw      string `json:"raw,omitempty"` // compiled location when resolved
	dotnet   bool   // parsed from a .NET trace: the path is the source file already
}

var (
	// V8 (Node, Chrome, Edge): "    at fn (file:line:col)" or "    at file:line:col"
	v8Frame = regexp.MustCompile(`^\s*at (?:(.+?) \()?(.+?):(\d+):(\d+)\)?\s*$`)
	// SpiderMonkey / JavaScriptCore (Firefox, Safari): "fn@file:line:col"
	geckoFrame = regexp.MustCompile(`^\s*(.*?)@(.+?):(\d+):(\d+)\s*$`)
)

// ParseStack extracts frames from a JavaScript or .NET stack trace. Unparseable lines are skipped.
func ParseStack(stack string) []Frame {
	var out []Frame
	for _, ln := range strings.Split(strings.ReplaceAll(stack, "\r\n", "\n"), "\n") {
		var fn, file, l, c string
		if m := v8Frame.FindStringSubmatch(ln); m != nil {
			fn, file, l, c = m[1], m[2], m[3], m[4]
		} else if m := geckoFrame.FindStringSubmatch(ln); m != nil {
			fn, file, l, c = m[1], m[2], m[3], m[4]
		} else if f, ok := parseDotnetLine(ln); ok {
			out = append(out, f)
			continue
		} else {
			continue
		}
		line, _ := strconv.Atoi(l)
		col, _ := strconv.Atoi(c)
		fn = strings.TrimPrefix(strings.TrimPrefix(fn, "async "), "new ")
		// Hermes (React Native): "at fn (address at /path/index.android.bundle:1:2345)".
		file = strings.TrimPrefix(file, "address at ")
		out = append(out, Frame{Function: fn, File: file, Line: line, Column: col})
	}
	return out
}

// Roots tell the resolver where an app's files live on this machine.
type Roots struct {
	AppRoot  string // directory with .next/ and the app's sources
	RepoRoot string // shown paths are relative to this
	PathMap  string // lanthra.path_map: "/src=backend;…", build paths to repo paths (docs/07 §6.1)
	Project  string // for uploaded maps (production builds, F12.16)
	Release  string // the run's release, to pick that release's uploaded maps
}

// Uploads finds an uploaded source map for a frame file (internal/sourcemaps).
type Uploads interface {
	Find(project, release, file string) (string, bool)
}

// Resolver resolves frames with source maps found next to compiled files.
type Resolver struct {
	Cache   Cache
	Uploads Uploads // optional: maps uploaded with `lanthra sourcemaps upload`
}

// Resolve maps every frame it can and marks frames of the user's own code (in-app).
// It reports "tam" when the first in-app frame is resolved, "kismi" when some frame is,
// and "yok" otherwise (docs/05 §3.2 symbolication).
func (r *Resolver) Resolve(frames []Frame, roots Roots) ([]Frame, string) {
	out := make([]Frame, len(frames))
	any := false
	for i, f := range frames {
		out[i] = r.resolveOne(f, roots)
		any = any || out[i].Resolved
	}
	for _, f := range out {
		if f.InApp {
			if f.Resolved {
				return out, "tam"
			}
			break
		}
	}
	if any {
		return out, "kismi"
	}
	return out, "yok"
}

func (r *Resolver) resolveOne(f Frame, roots Roots) Frame {
	if f.dotnet {
		return resolveDotnet(f, roots)
	}
	f.InApp = false
	if isLibrary(f.File) {
		return f
	}
	compiled, ok := localCompiledPath(f.File, roots.AppRoot)
	if ok {
		if m, err := r.Cache.Load(compiled + ".map"); err == nil {
			if p, ok := m.Lookup(f.Line, f.Column); ok {
				src := sourcePath(p.Source, filepath.Dir(compiled), roots.AppRoot)
				f.Raw = f.File + ":" + strconv.Itoa(f.Line) + ":" + strconv.Itoa(f.Column)
				f.Line, f.Column, f.Resolved = p.Line, p.Column, true
				if p.Name != "" && (f.Function == "" || len(f.Function) <= 2) {
					f.Function = p.Name // minified names ("n") replaced by the original
				}
				f.InApp = inApp(src, roots.AppRoot)
				f.File = display(src, roots)
				return f
			}
		}
	}
	if r.Uploads != nil && roots.Project != "" {
		if mp, ok := r.Uploads.Find(roots.Project, roots.Release, f.File); ok {
			if m, err := r.Cache.Load(mp); err == nil {
				if p, ok := m.Lookup(f.Line, f.Column); ok {
					src := uploadedSource(p.Source)
					f.Raw = f.File + ":" + strconv.Itoa(f.Line) + ":" + strconv.Itoa(f.Column)
					f.Line, f.Column, f.Resolved = p.Line, p.Column, true
					if p.Name != "" && (f.Function == "" || len(f.Function) <= 2) {
						f.Function = p.Name
					}
					f.InApp = src != "" && !strings.Contains(src, "node_modules/") && !strings.HasPrefix(src, ".next/") &&
						!strings.HasPrefix(src, "webpack/") && !strings.HasPrefix(src, "[turbopack]")
					f.File = src
					return f
				}
			}
		}
	}
	// Not resolvable: an already-original path of the project is still the user's code.
	local := fromFileURL(f.File)
	if (filepath.IsAbs(local) || drivePath(local)) && !strings.Contains(local, ".next") && inApp(local, roots.AppRoot) {
		f.InApp, f.Resolved = true, true
		f.File = display(local, roots)
	}
	return f
}

func isLibrary(file string) bool {
	f := strings.ReplaceAll(file, "\\", "/")
	return strings.HasPrefix(f, "node:") || strings.Contains(f, "/node_modules/") ||
		strings.HasPrefix(f, "chrome-extension://") || strings.HasPrefix(f, "moz-extension://") ||
		strings.HasPrefix(f, "safari-extension://") || f == "native" || f == "<anonymous>" ||
		strings.HasPrefix(f, "internal/")
}

// localCompiledPath turns a frame file (disk path, file:// URL or the app's /_next/ URL)
// into a compiled file on this machine.
func localCompiledPath(file, appRoot string) (string, bool) {
	if strings.HasPrefix(file, "http://") || strings.HasPrefix(file, "https://") {
		u, err := url.Parse(file)
		if err != nil || appRoot == "" || !strings.HasPrefix(u.Path, "/_next/") {
			return "", false
		}
		rest := strings.TrimPrefix(u.Path, "/_next/")
		// Production builds serve .next/static; the Turbopack dev server .next/dev/static.
		for _, base := range []string{".next", filepath.Join(".next", "dev")} {
			p := filepath.Join(appRoot, base, filepath.FromSlash(rest))
			if _, err := os.Stat(p); err == nil {
				return p, true
			}
		}
		return "", false
	}
	p := fromFileURL(file)
	if !filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

func fromFileURL(s string) string {
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
		if len(s) > 2 && s[0] == '/' && s[2] == ':' { // file:///C:/x → C:/x
			s = s[1:]
		}
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
	}
	return filepath.FromSlash(s)
}

// sourcePath makes a map's source entry an absolute local path.
func sourcePath(src, mapDir, appRoot string) string {
	switch {
	case strings.HasPrefix(src, "file://"):
		return fromFileURL(src)
	case strings.HasPrefix(src, "turbopack:///[project]/"):
		return filepath.Join(appRoot, filepath.FromSlash(unescape(strings.TrimPrefix(src, "turbopack:///[project]/"))))
	case strings.HasPrefix(src, "webpack://"):
		rest := strings.TrimPrefix(src, "webpack://")
		if i := strings.Index(rest, "/"); i >= 0 {
			rest = rest[i+1:]
		}
		return filepath.Join(appRoot, filepath.FromSlash(unescape(strings.TrimPrefix(rest, "./"))))
	}
	s := unescape(src)
	if filepath.IsAbs(filepath.FromSlash(s)) {
		return filepath.FromSlash(s)
	}
	return filepath.Join(mapDir, filepath.FromSlash(s))
}

func unescape(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

func inApp(abs, appRoot string) bool {
	if appRoot == "" {
		return !strings.Contains(abs, "node_modules")
	}
	rel, ok := relAny(appRoot, abs)
	return ok && !strings.Contains(rel, "node_modules/") && !strings.HasPrefix(rel, ".next/")
}

// drivePath reports a Windows path (C:\x or C:/x) on any OS: a server on Linux, in a container
// or in CI, still receives frames from apps that run on Windows.
func drivePath(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		(p[0] >= 'A' && p[0] <= 'Z' || p[0] >= 'a' && p[0] <= 'z')
}

// relAny is p relative to base with forward slashes, false when p is outside base. Windows
// paths are compared as text, since filepath only understands them on Windows.
func relAny(base, p string) (string, bool) {
	if drivePath(p) {
		return relSlash(base, slashPath(p))
	}
	rel, err := filepath.Rel(filepath.FromSlash(base), p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return path.Clean(filepath.ToSlash(rel)), true
}

// display shows a path relative to the repo root (forward slashes), as agents expect.
func display(abs string, roots Roots) string {
	for _, base := range []string{roots.RepoRoot, roots.AppRoot} {
		if base == "" {
			continue
		}
		if rel, ok := relAny(base, abs); ok {
			return rel
		}
	}
	if drivePath(abs) {
		return slashPath(abs)
	}
	return filepath.ToSlash(abs)
}

// uploadedSource turns a map's source entry into a project-relative path. Uploaded maps come
// from another machine, so there is no local root to resolve against.
func uploadedSource(src string) string {
	switch {
	case strings.HasPrefix(src, "turbopack:///[project]/"):
		src = strings.TrimPrefix(src, "turbopack:///[project]/")
	case strings.HasPrefix(src, "webpack://"):
		rest := strings.TrimPrefix(src, "webpack://")
		if i := strings.Index(rest, "/"); i >= 0 {
			rest = rest[i+1:]
		}
		src = rest
	case strings.HasPrefix(src, "file://"):
		src = filepath.ToSlash(fromFileURL(src))
	}
	src = path.Clean(strings.TrimPrefix(unescape(src), "./"))
	for strings.HasPrefix(src, "../") {
		src = strings.TrimPrefix(src, "../")
	}
	return src
}
