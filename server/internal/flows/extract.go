// Package flows turns traces into flows (F3): named, countable shapes of what users do.
// Rules: docs/04-mimari.md §4.4–4.6, docs/05-veri-modeli.md §4.1–4.4 and §6.2.
package flows

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
)

// Step kinds (lanes on the line map).
const (
	KindScreen   = "ekran"
	KindRequest  = "istek"
	KindService  = "servis"
	KindData     = "veri"
	KindExternal = "dis"
	KindJob      = "is"
)

// Trigger kinds.
const (
	TriggerAction  = "eylem"
	TriggerLoad    = "yukleme"
	TriggerRequest = "istek"
	TriggerJob     = "is"
)

// Step is one meaningful stop in a run.
type Step struct {
	Seq        int    `json:"seq"`
	Key        string `json:"key"`
	Kind       string `json:"kind"`
	Parent     int    `json:"parent"` // seq of the step we came from; -1 for the first
	Service    string `json:"service"`
	Technical  string `json:"technical"` // "POST /api/siparis", "select siparisler", "POST 127.0.0.1/odeme"
	Repeat     int    `json:"repeat"`    // consecutive repeats under the same parent (N+1 shows here)
	DurationUS int64  `json:"duration_us"`
	Error      bool   `json:"error"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

// Run is one trace reduced to a flow run.
type Run struct {
	ProjectID   string
	Env         string
	TraceID     string
	FlowID      string
	ShapeID     string
	TriggerKind string
	TriggerKey  string
	Screen      string
	ActionLabel string
	Name        string // temporary rule-based name until the plain-language layer (F6)
	Start       time.Time
	DurationUS  int64
	Outcome     string // tamam, hata
	FailedSeq   int    // -1 when none
	ReleaseID   string
	SessionID   string
	// Weight is 1 / the app's head-sampling rate: how many real runs this one stands for.
	Weight float64
	Steps  []Step
	// SpanSeq maps every span to the step it belongs to (its own step or the nearest
	// meaningful ancestor's); -1 for spans above the first step. Used to place errors (F5.14).
	SpanSeq map[string]int `json:"-"`
}

// Extract reduces one trace. ok is false when the trace has nothing to show as a flow
// (e.g. only internal spans).
func Extract(spans []model.Span, exs []model.Exception) (Run, bool) {
	if len(spans) == 0 {
		return Run{}, false
	}
	byID := make(map[string]*model.Span, len(spans))
	children := map[string][]*model.Span{}
	for i := range spans {
		s := &spans[i]
		byID[s.SpanID] = s
	}
	var roots []*model.Span
	for i := range spans {
		s := &spans[i]
		if s.ParentSpanID != "" && byID[s.ParentSpanID] != nil {
			children[s.ParentSpanID] = append(children[s.ParentSpanID], s)
		} else {
			roots = append(roots, s)
		}
	}
	for _, c := range children {
		sort.SliceStable(c, func(i, j int) bool { return c[i].Start.Before(c[j].Start) })
	}
	sort.SliceStable(roots, func(i, j int) bool {
		return rootRank(roots[i]) < rootRank(roots[j]) || (rootRank(roots[i]) == rootRank(roots[j]) && roots[i].Start.Before(roots[j].Start))
	})

	errSpans := map[string]bool{}
	for _, e := range exs {
		if e.SpanID != "" {
			errSpans[e.SpanID] = true
		}
	}

	root := roots[0]
	// A server-side outgoing call with no request, action or job above it is the framework's
	// own background work (e.g. Next.js checking npm for updates), not a user flow.
	if root.Kind == model.KindClient && root.Attrs["lanthra.step"] != "fetch" {
		return Run{}, false
	}
	// A CORS preflight is the browser asking permission before the real request (a web app
	// calling an API on another origin); it is not something the person did. One that fails
	// stays visible: a broken preflight blocks the real request.
	if root.Kind == model.KindServer && root.HTTPMethod == "OPTIONS" && len(roots) == 1 && root.HTTPStatus < 400 && len(exs) == 0 {
		return Run{}, false
	}
	r := Run{
		ProjectID: root.ProjectID, Env: root.Env, TraceID: root.TraceID, Start: root.Start,
		DurationUS: root.DurationUS, ReleaseID: root.ReleaseID, FailedSeq: -1,
		SessionID: root.Attrs["lanthra.session"], SpanSeq: map[string]int{},
	}

	// Walk the tree; meaningful spans become steps linked to their nearest meaningful ancestor.
	var walk func(s *model.Span, parentSeq int, parentKey string)
	walk = func(s *model.Span, parentSeq int, parentKey string) {
		st, ok := stepOf(s, children[s.SpanID], byID)
		seq := parentSeq
		key := parentKey
		if ok {
			st.Error = s.Status == model.StatusError || errSpans[s.SpanID] || subtreeError(s, children, errSpans)
			// Consecutive repeat of the same step under the same parent: count it (N+1).
			if n := len(r.Steps); n > 0 && r.Steps[n-1].Key == st.Key && r.Steps[n-1].Parent == parentSeq {
				prev := &r.Steps[n-1]
				prev.Repeat++
				prev.DurationUS += st.DurationUS
				prev.Error = prev.Error || st.Error
				seq, key = prev.Seq, prev.Key
			} else {
				st.Seq = len(r.Steps)
				st.Parent = parentSeq
				st.Repeat = 1
				r.Steps = append(r.Steps, st)
				seq, key = st.Seq, st.Key
			}
		}
		r.SpanSeq[s.SpanID] = seq
		for _, c := range children[s.SpanID] {
			walk(c, seq, key)
		}
	}
	walk(root, -1, "")
	// Orphan roots (e.g. server spans whose browser parent never arrived) hang under the first step.
	for _, o := range roots[1:] {
		walk(o, min(0, len(r.Steps)-1), "")
	}
	if len(r.Steps) == 0 {
		return Run{}, false
	}

	trigger(&r, root, r.Steps[0])
	for _, st := range r.Steps {
		if st.Error && r.FailedSeq < 0 {
			r.FailedSeq = st.Seq
		}
	}
	r.Outcome = "tamam"
	if r.FailedSeq >= 0 || hasBrowserError(exs) {
		r.Outcome = "hata"
	}

	r.FlowID = hash16(r.ProjectID + "\x00" + r.TriggerKey)
	r.ShapeID = shapeID(r.Steps)
	r.Weight = weight(spans)
	if r.ReleaseID == "" { // a browser root has no release; the server part of the trace does
		for _, s := range spans {
			if s.ReleaseID != "" {
				r.ReleaseID = s.ReleaseID
				break
			}
		}
	}
	return r, true
}

// rootRank prefers a browser action, then a page load, then a server request as the trace root.
func rootRank(s *model.Span) int {
	switch s.Attrs["lanthra.step"] {
	case "action":
		return 0
	case "page":
		return 1
	}
	if s.Kind == model.KindServer {
		return 2
	}
	return 3
}

func stepOf(s *model.Span, kids []*model.Span, byID map[string]*model.Span) (Step, bool) {
	st := Step{Service: s.Service, DurationUS: s.DurationUS, HTTPStatus: s.HTTPStatus}
	switch s.Attrs["lanthra.step"] {
	case "action", "page", "route":
		if s.Attrs["lanthra.step"] == "route" {
			return st, false
		}
		screen := s.Attrs["lanthra.screen"]
		st.Kind, st.Key, st.Technical = KindScreen, "ekran|"+s.ProjectID+"|"+screen, screen
		return st, true
	}
	switch s.Kind {
	case model.KindServer:
		route := s.HTTPRoute
		// Next.js reports unmatched requests with the route "/_not-found"; the requested
		// path (templated) says what the app actually called.
		if (route == "" || route == "/_not-found") && s.URLPath != "" {
			route = PathTemplate(s.URLPath)
		}
		if route == "" {
			route = PathTemplate(s.URLPath)
		}
		if route == "" {
			route = s.Name
		}
		tech := strings.TrimSpace(s.HTTPMethod + " " + route)
		st.Kind, st.Key, st.Technical = KindRequest, "istek|"+s.Service+"|"+tech, tech
		return st, true
	case model.KindConsumer:
		st.Kind, st.Key, st.Technical = KindJob, "is|"+s.Service+"|"+s.Name, s.Name
		return st, true
	case model.KindClient:
		if s.DBSystem != "" {
			target := s.DBCollection
			if s.DBNamespace != "" && target != "" {
				target = s.DBNamespace + "." + target
			}
			if target == "" {
				target = "?"
			}
			op := strings.ToLower(s.DBOperation)
			st.Kind, st.Key, st.Technical = KindData, fmt.Sprintf("veri|%s|%s|%s", s.DBSystem, target, op), strings.TrimSpace(op+" "+target)
			return st, true
		}
		if s.HTTPMethod == "" && s.URLPath == "" {
			return st, false
		}
		// A call answered by a measured server span is not a step itself; that server span is.
		for _, k := range kids {
			if k.Kind == model.KindServer {
				return st, false
			}
		}
		// Browser calls to its own app with no server span: show as a request of the app.
		if s.Attrs["lanthra.step"] == "fetch" {
			tech := strings.TrimSpace(s.HTTPMethod + " " + PathTemplate(s.URLPath))
			st.Kind, st.Key, st.Technical = KindRequest, "istek|?|"+tech, tech
			return st, true
		}
		tech := strings.TrimSpace(s.HTTPMethod + " " + s.ServerAddress + PathTemplate(s.URLPath))
		st.Kind, st.Key, st.Technical = KindExternal, "dis|"+s.ServerAddress+"|"+strings.TrimSpace(s.HTTPMethod+" "+PathTemplate(s.URLPath)), tech
		return st, true
	}
	return st, false
}

func subtreeError(s *model.Span, children map[string][]*model.Span, errSpans map[string]bool) bool {
	// Internal spans under a step belong to it (Next puts the exception on an inner span).
	for _, c := range children[s.SpanID] {
		if c.Kind != model.KindInternal {
			continue
		}
		if c.Status == model.StatusError || errSpans[c.SpanID] || subtreeError(c, children, errSpans) {
			return true
		}
	}
	return false
}

func hasBrowserError(exs []model.Exception) bool {
	for _, e := range exs {
		if e.Source == "browser" && !e.Handled {
			return true
		}
	}
	return false
}

func trigger(r *Run, root *model.Span, first Step) {
	switch root.Attrs["lanthra.step"] {
	case "action":
		label := normLabel(root.Attrs["lanthra.action.label"])
		r.TriggerKind = TriggerAction
		r.TriggerKey = first.Key + "|" + label
		r.Screen = root.Attrs["lanthra.screen"]
		r.ActionLabel = label
		r.Name = fmt.Sprintf("%s · %s", label, screenName(r.Screen))
	case "page", "fetch":
		r.TriggerKind = TriggerLoad
		screen := root.Attrs["lanthra.screen"]
		r.TriggerKey = "ekran|" + r.ProjectID + "|" + screen + "|yukleme"
		r.Screen = screen
		r.Name = screenName(screen) + " açılışı"
	default:
		r.TriggerKind = TriggerRequest
		if first.Kind == KindJob {
			r.TriggerKind = TriggerJob
		}
		r.TriggerKey = first.Key
		r.Name = first.Technical
	}
}

func screenName(route string) string {
	if route == "" {
		return "Bilinmeyen ekran"
	}
	return route + " ekranı"
}

var spaces = regexp.MustCompile(`\s+`)

// normLabel: NFC, collapsed spaces, at most 60 characters. Case is kept on purpose
// (Turkish i/İ case mapping depends on locale).
func normLabel(s string) string {
	s = strings.TrimSpace(spaces.ReplaceAllString(norm.NFC.String(s), " "))
	if utf8.RuneCountInString(s) > 60 {
		s = string([]rune(s)[:60])
	}
	return s
}

func shapeID(steps []Step) string {
	keyOf := make(map[int]string, len(steps))
	for _, s := range steps {
		keyOf[s.Seq] = s.Key
	}
	edges := map[string]bool{}
	for _, s := range steps {
		src := "∅"
		if s.Parent >= 0 {
			src = keyOf[s.Parent]
		}
		edges[src+" → "+s.Key] = true
	}
	list := make([]string, 0, len(edges))
	for e := range edges {
		list = append(list, e)
	}
	sort.Strings(list) // order differences do not change the shape (F3.5)
	return hash16(strings.Join(list, "\n"))
}

func hash16(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

var (
	uuidSeg  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	hexSeg   = regexp.MustCompile(`^[0-9a-fA-F]{16,}$`)
	numSeg   = regexp.MustCompile(`^\d+$`)
	mixedSeg = regexp.MustCompile(`^[A-Za-z0-9_-]*\d[A-Za-z0-9_-]*$`)
	colonSeg = regexp.MustCompile(`^:([A-Za-z_][A-Za-z0-9_]*)$`)
	braceSeg = regexp.MustCompile(`^\{([A-Za-z_][A-Za-z0-9_]*)\}$`)
)

// PathTemplate turns a concrete path into a template (F3.2): framework placeholders become
// "[name]"; ids (numbers, UUIDs, long hex, long tokens with digits) become "[id]".
func PathTemplate(p string) string {
	if p == "" {
		return ""
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		switch {
		case s == "":
		case colonSeg.MatchString(s):
			segs[i] = "[" + colonSeg.FindStringSubmatch(s)[1] + "]"
		case braceSeg.MatchString(s):
			segs[i] = "[" + braceSeg.FindStringSubmatch(s)[1] + "]"
		case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"):
		case numSeg.MatchString(s), uuidSeg.MatchString(s), hexSeg.MatchString(s):
			segs[i] = "[id]"
		case len(s) >= 12 && mixedSeg.MatchString(s):
			segs[i] = "[id]"
		}
	}
	return strings.Join(segs, "/")
}

// weight is 1 / the lowest head-sampling rate any part of the trace reported (1 when none).
func weight(spans []model.Span) float64 {
	w := 1.0
	for _, s := range spans {
		if v, err := strconv.ParseFloat(s.Attrs["lanthra.sample_rate"], 64); err == nil && v > 0 && v < 1 && 1/v > w {
			w = 1 / v
		}
	}
	return w
}
