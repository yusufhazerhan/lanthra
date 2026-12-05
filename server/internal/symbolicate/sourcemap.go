// Package symbolicate maps compiled stack positions back to source files (F5.10).
// F0.6 showed OpenTelemetry stack traces from Next.js point at compiled chunks even in dev,
// and that --enable-source-maps does not help; Lanthra resolves them itself from .map files.
package symbolicate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Position is a resolved original location (1-based line and column).
type Position struct {
	Source string
	Line   int
	Column int
	Name   string
}

type rawMap struct {
	Version    int      `json:"version"`
	Sources    []string `json:"sources"`
	SourceRoot string   `json:"sourceRoot"`
	Names      []string `json:"names"`
	Mappings   string   `json:"mappings"`
	Sections   []struct {
		Offset struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"offset"`
		Map *rawMap `json:"map"`
	} `json:"sections"`
}

type segment struct {
	genCol, src, line, col, name int // name = -1 when absent
}

// Map is a parsed (possibly sectioned) source map.
type Map struct {
	sources  []string
	names    []string
	lines    [][]segment
	sections []section
}

type section struct {
	line, col int
	m         *Map
}

// Parse decodes a source map (v3), including index maps with sections (Turbopack).
func Parse(data []byte) (*Map, error) {
	var r rawMap
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	return build(&r)
}

func build(r *rawMap) (*Map, error) {
	if len(r.Sections) > 0 {
		m := &Map{}
		for _, s := range r.Sections {
			if s.Map == nil {
				continue
			}
			sub, err := build(s.Map)
			if err != nil {
				return nil, err
			}
			m.sections = append(m.sections, section{line: s.Offset.Line, col: s.Offset.Column, m: sub})
		}
		return m, nil
	}
	m := &Map{names: r.Names}
	for _, s := range r.Sources {
		if r.SourceRoot != "" && !strings.Contains(s, "://") && !strings.HasPrefix(s, "/") {
			s = strings.TrimSuffix(r.SourceRoot, "/") + "/" + s
		}
		m.sources = append(m.sources, s)
	}
	lines, err := decodeMappings(r.Mappings)
	if err != nil {
		return nil, err
	}
	m.lines = lines
	return m, nil
}

// Lookup resolves a 1-based generated line and column.
func (m *Map) Lookup(line, col int) (Position, bool) {
	l, c := line-1, col-1
	if len(m.sections) > 0 {
		var hit *section
		for i := range m.sections {
			s := &m.sections[i]
			if s.line < l || (s.line == l && s.col <= c) {
				hit = s
			} else {
				break
			}
		}
		if hit == nil {
			return Position{}, false
		}
		rc := c
		if hit.line == l {
			rc = c - hit.col
		}
		return hit.m.Lookup(l-hit.line+1, rc+1)
	}
	if l < 0 || l >= len(m.lines) {
		return Position{}, false
	}
	segs := m.lines[l]
	// Last segment starting at or before the column.
	i := sort.Search(len(segs), func(i int) bool { return segs[i].genCol > c }) - 1
	if i < 0 || segs[i].src < 0 || segs[i].src >= len(m.sources) {
		return Position{}, false
	}
	s := segs[i]
	p := Position{Source: m.sources[s.src], Line: s.line + 1, Column: s.col + 1}
	if s.name >= 0 && s.name < len(m.names) {
		p.Name = m.names[s.name]
	}
	return p, true
}

const b64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

var b64val = func() [256]int {
	var t [256]int
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(b64); i++ {
		t[b64[i]] = i
	}
	return t
}()

func decodeMappings(s string) ([][]segment, error) {
	var lines [][]segment
	var cur []segment
	src, line, col, name := 0, 0, 0, 0
	i := 0
	readVLQ := func() (int, error) {
		v, shift := 0, 0
		for {
			if i >= len(s) {
				return 0, errors.New("eşleme dizgisi yarım")
			}
			d := b64val[s[i]]
			if d < 0 {
				return 0, fmt.Errorf("geçersiz base64 karakteri %q", s[i])
			}
			i++
			v += (d & 31) << shift
			if d&32 == 0 {
				break
			}
			shift += 5
		}
		if v&1 == 1 {
			return -(v >> 1), nil
		}
		return v >> 1, nil
	}
	genCol := 0
	for i <= len(s) {
		if i == len(s) || s[i] == ';' {
			lines = append(lines, cur)
			cur = nil
			genCol = 0
			i++
			continue
		}
		if s[i] == ',' {
			i++
			continue
		}
		d, err := readVLQ()
		if err != nil {
			return nil, err
		}
		genCol += d
		seg := segment{genCol: genCol, src: -1, name: -1}
		if i < len(s) && s[i] != ',' && s[i] != ';' {
			ds, err := readVLQ()
			if err != nil {
				return nil, err
			}
			dl, err := readVLQ()
			if err != nil {
				return nil, err
			}
			dc, err := readVLQ()
			if err != nil {
				return nil, err
			}
			src += ds
			line += dl
			col += dc
			seg.src, seg.line, seg.col = src, line, col
			if i < len(s) && s[i] != ',' && s[i] != ';' {
				dn, err := readVLQ()
				if err != nil {
					return nil, err
				}
				name += dn
				seg.name = name
			}
		}
		cur = append(cur, seg)
	}
	for _, l := range lines {
		sort.SliceStable(l, func(a, b int) bool { return l[a].genCol < l[b].genCol })
	}
	return lines, nil
}

// Cache loads maps from disk and reloads them when the file changes (dev rebuilds).
type Cache struct {
	mu sync.Mutex
	m  map[string]cached
}

type cached struct {
	mod time.Time
	mp  *Map
	err error
}

// Load returns the map at path, or an error if it is missing or unreadable.
func (c *Cache) Load(path string) (*Map, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]cached{}
	}
	if e, ok := c.m[path]; ok && e.mod.Equal(fi.ModTime()) {
		c.mu.Unlock()
		return e.mp, e.err
	}
	c.mu.Unlock()
	data, err := os.ReadFile(path)
	var mp *Map
	if err == nil {
		mp, err = Parse(data)
	}
	c.mu.Lock()
	c.m[path] = cached{mod: fi.ModTime(), mp: mp, err: err}
	if len(c.m) > 500 { // dev servers create many chunks; keep the cache bounded
		for k := range c.m {
			delete(c.m, k)
			break
		}
	}
	c.mu.Unlock()
	return mp, err
}
