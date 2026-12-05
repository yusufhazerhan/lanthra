// Package sourcemaps keeps uploaded source maps (F12.16, docs/12 §10). A production build is
// minified and runs on another machine, so its maps cannot be read from the app's folder as in
// development; `lanthra sourcemaps upload` sends them here once per release.
//
// Layout: <dir>/<project>/<release>/<path>.map, where <path> is the compiled file's path inside
// the build folder (for Next.js: "static/chunks/abc.js", "server/app/page.js"). A stack frame is
// matched by the part of its file after "/_next/" (browser URL) or ".next/" (server path).
package sourcemaps

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// KeepReleases is how many releases are kept per project (docs/12 §7: last 50).
const KeepReleases = 50

var (
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	// ErrBadPath rejects anything that could escape the folder or is not a map.
	ErrBadPath = errors.New("geçersiz harita yolu: build klasörüne göreli, .map ile biten bir yol olmalı")
	// ErrExists: this release already has this map; uploads never overwrite.
	ErrExists = errors.New("bu sürüm için bu harita zaten yüklü")
)

// Store is a folder of uploaded maps.
type Store struct {
	Dir string
}

func cleanRel(rel string) (string, error) {
	rel = strings.TrimPrefix(strings.ReplaceAll(rel, "\\", "/"), "/")
	c := path.Clean(rel)
	if c == "." || strings.HasPrefix(c, "../") || c == ".." || !strings.HasSuffix(c, ".map") || strings.Contains(c, ":") {
		return "", ErrBadPath
	}
	return c, nil
}

// Save stores one map. Releases beyond KeepReleases are pruned, oldest first.
func (s *Store) Save(project, release, rel string, data []byte) error {
	if !nameRe.MatchString(project) || !nameRe.MatchString(release) {
		return fmt.Errorf("proje ya da sürüm adı geçersiz (harf, rakam, . _ -)")
	}
	c, err := cleanRel(rel)
	if err != nil {
		return err
	}
	dst := filepath.Join(s.Dir, project, release, filepath.FromSlash(c))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// Write once per release (docs/12 §10.3): a leaked key must not replace the maps the agent
	// relies on for file:line. A new build is a new release.
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, os.ErrExist) {
		return ErrExists
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	now := time.Now()
	_ = os.Chtimes(filepath.Join(s.Dir, project, release), now, now) // newest release first
	return s.prune(project)
}

// Release is one uploaded release.
type Release struct {
	Name     string    `json:"release"`
	Maps     int       `json:"maps"`
	Uploaded time.Time `json:"uploaded"`
}

// Releases lists a project's releases, newest first.
func (s *Store) Releases(project string) ([]Release, error) {
	if !nameRe.MatchString(project) {
		return nil, nil
	}
	entries, err := os.ReadDir(filepath.Join(s.Dir, project))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Release
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		n := 0
		_ = filepath.WalkDir(filepath.Join(s.Dir, project, e.Name()), func(_ string, d os.DirEntry, _ error) error {
			if d != nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".map") {
				n++
			}
			return nil
		})
		out = append(out, Release{Name: e.Name(), Maps: n, Uploaded: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Uploaded.After(out[j].Uploaded) })
	return out, nil
}

func (s *Store) prune(project string) error {
	rs, err := s.Releases(project)
	if err != nil || len(rs) <= KeepReleases {
		return err
	}
	for _, r := range rs[KeepReleases:] {
		if err := os.RemoveAll(filepath.Join(s.Dir, project, r.Name)); err != nil {
			return err
		}
	}
	return nil
}

// Key is the part of a frame's file that names the compiled file inside the build folder.
func Key(file string) string {
	f := strings.ReplaceAll(file, "\\", "/")
	if i := strings.Index(f, "?"); i >= 0 {
		f = f[:i]
	}
	for _, marker := range []string{"/_next/", ".next/"} {
		if i := strings.LastIndex(f, marker); i >= 0 {
			k := f[i+len(marker):]
			return strings.TrimPrefix(k, "dev/") // Turbopack dev serves .next/dev/static
		}
	}
	// A React Native release build runs one bundle; its composed Hermes map is uploaded as
	// <bundle>.map (index.android.bundle.map, main.jsbundle.map).
	if base := f[strings.LastIndex(f, "/")+1:]; base == "index.android.bundle" || base == "main.jsbundle" {
		return base
	}
	return ""
}

// Find returns the stored map for a frame file: the given release first, else the newest
// release that has it.
func (s *Store) Find(project, release, file string) (string, bool) {
	key := Key(file)
	if key == "" || s == nil || s.Dir == "" || !nameRe.MatchString(project) {
		return "", false
	}
	c, err := cleanRel(key + ".map")
	if err != nil {
		return "", false
	}
	try := func(rel string) (string, bool) {
		p := filepath.Join(s.Dir, project, rel, filepath.FromSlash(c))
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
		return "", false
	}
	if release != "" && nameRe.MatchString(release) {
		if p, ok := try(release); ok {
			return p, true
		}
	}
	rs, _ := s.Releases(project)
	for _, r := range rs {
		if p, ok := try(r.Name); ok {
			return p, true
		}
	}
	return "", false
}
