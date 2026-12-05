// Package scrub removes personal data and secrets before anything is stored (F1.12).
// Basic rules only; advanced, configurable rules come in F12.
package scrub

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Masked is what replaced values look like.
const Masked = "?"

var sensitiveAttr = regexp.MustCompile(`(?i)(authorization|cookie|set-cookie|password|passwd|secret|token|api[-_.]?key|session)`)

// DropAttr reports whether an attribute must never be stored (headers and credential-like keys).
func DropAttr(key string) bool {
	k := strings.ToLower(key)
	if strings.HasPrefix(k, "http.request.header.") || strings.HasPrefix(k, "http.response.header.") {
		name := k[strings.LastIndex(k, ".")+1:]
		return sensitiveAttr.MatchString(name)
	}
	return sensitiveAttr.MatchString(k)
}

// Query keeps query-string keys (sorted, for stable grouping) and masks every value.
func Query(raw string) string {
	raw = strings.TrimPrefix(raw, "?")
	if raw == "" {
		return ""
	}
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return Masked
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = url.QueryEscape(k) + "=" + Masked
	}
	return strings.Join(parts, "&")
}

// SplitURL separates path and scrubbed query from a full URL or a path with query.
func SplitURL(raw string) (path, query string) {
	if raw == "" {
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		if i := strings.IndexByte(raw, '?'); i >= 0 {
			return Path(raw[:i]), Query(raw[i+1:])
		}
		return Path(raw), ""
	}
	return Path(u.EscapedPath()), Query(u.RawQuery)
}

var (
	sqlString = regexp.MustCompile(`'(?:[^']|'')*'`)
	sqlNumber = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	sqlInList = regexp.MustCompile(`(?i)\bIN\s*\(\s*\?(?:\s*,\s*\?)*\s*\)`)
	spaces    = regexp.MustCompile(`\s+`)
)

// SQL replaces literals with placeholders so values never reach storage and equal queries
// group together. "IN (?, ?, ?)" collapses to "IN (?)".
func SQL(q string) string {
	if q == "" {
		return ""
	}
	q = sqlString.ReplaceAllString(q, Masked)
	q = sqlNumber.ReplaceAllString(q, Masked)
	q = sqlInList.ReplaceAllString(q, "IN (?)")
	return strings.TrimSpace(spaces.ReplaceAllString(q, " "))
}

// Name scrubs a span name. Some SDKs put the full request URL in the name
// (@vercel/otel: "fetch GET http://host/rest/v1/t?id=eq.1"); query values are masked
// the same way as in url.query, then free-text rules apply.
func Name(s string) string {
	if strings.Contains(s, "?") {
		parts := strings.Fields(s)
		for i, p := range parts {
			q := strings.IndexByte(p, '?')
			if q < 0 || !(strings.Contains(p[:q], "://") || strings.HasPrefix(p, "/")) {
				continue
			}
			if masked := Query(p[q+1:]); masked != "" {
				parts[i] = p[:q] + "?" + masked
			} else {
				parts[i] = p[:q]
			}
		}
		s = strings.Join(parts, " ")
	}
	return Text(s)
}
