// Package issues turns failing runs into issues (F5): one root cause per trace, grouped by a
// stable fingerprint, placed on the flow step where it broke.
// Rules: docs/07-hata-ve-istem.md §2–§7 and §13, docs/05-veri-modeli.md §4.5–4.6 and §6.1.
package issues

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// Issue kinds.
const (
	KindError   = "hata"     // server exception
	KindHTTP    = "http"     // failing response without an exception
	KindBrowser = "tarayici" // browser exception
)

// Occurrence is one failing run reduced to its root cause.
type Occurrence struct {
	IssueID       string
	Kind          string
	ErrorType     string
	Title         string // technical title: "TypeError: Cannot read …", "POST /api/sepet → 404"
	Message       string // original message (scrubbed at ingest)
	StepKey       string
	StepKind      string
	StepTechnical string
	Screen        string
	FlowID        string
	FailedSeq     int
	TraceID       string
	TS            time.Time
	ReleaseID     string
	SessionID     string
	ExceptionID   string
	Frames        []symbolicate.Frame
	TopFrame      *symbolicate.Frame
	Symbolication string
	Request       map[string]any // method, route, status; never bodies or parameter values
	HTTPStatus    int            // status of the failing step, if any
	FailedSteps   []string       // other failing steps: kind|target|status
	Plain         *plain.Match   // plain-language catalog hit (F6); nil when unknown
}

// RootsFunc returns where a service's files live (from its resource attributes).
type RootsFunc func(service string) symbolicate.Roots

// Options configure noise rules.
type Options struct {
	Dev bool // local development: hot-reload artefacts are ignored (G2)
}

// reportedStatus are 4xx codes that open an issue by default (docs/07 §2.2); 400 and 409 are
// "bilgi" and wait for the severity work; other 4xx are ignored.
var reportedStatus = map[int]bool{401: true, 403: true, 404: true, 405: true, 415: true, 422: true, 429: true}

// Derive returns the root-cause occurrence of a run, or nil when the run did not fail.
func Derive(run flows.Run, spans []model.Span, exs []model.Exception, roots RootsFunc, res *symbolicate.Resolver, o Options) *Occurrence {
	occ := rootCause(run, spans, exs, roots, res, o)
	if occ == nil {
		return nil
	}
	for _, st := range run.Steps {
		if st.Seq == occ.FailedSeq && occ.HTTPStatus == 0 {
			occ.HTTPStatus = st.HTTPStatus
		}
		if st.Error || st.HTTPStatus >= 400 {
			target := st.Technical
			if st.Kind == flows.KindExternal {
				if f := strings.Fields(st.Technical); len(f) == 2 {
					target = strings.SplitN(f[1], "/", 2)[0]
				}
			}
			occ.FailedSteps = append(occ.FailedSteps, fmt.Sprintf("%s|%s|%d", st.Kind, target, st.HTTPStatus))
		}
	}
	if m, ok := plain.Describe(plain.Input{
		Kind: occ.Kind, ErrorType: occ.ErrorType, Message: occ.Message, HTTPStatus: occ.HTTPStatus,
		StepKind: occ.StepKind, StepTechnical: occ.StepTechnical, Screen: occ.Screen, FailedSteps: occ.FailedSteps,
	}); ok {
		occ.Plain = &m
	}
	return occ
}

func rootCause(run flows.Run, spans []model.Span, exs []model.Exception, roots RootsFunc, res *symbolicate.Resolver, o Options) *Occurrence {
	byID := map[string]*model.Span{}
	for i := range spans {
		byID[spans[i].SpanID] = &spans[i]
	}
	depth := func(id string) int {
		d := 0
		for s := byID[id]; s != nil && s.ParentSpanID != "" && d < 1000; s = byID[s.ParentSpanID] {
			d++
		}
		return d
	}

	var server, browser []model.Exception
	for _, e := range exs {
		if noise(e, o) {
			continue
		}
		if e.Source == "browser" {
			browser = append(browser, e)
		} else if handledByApp(e, byID) {
			continue // the app answered 4xx on purpose; the 4xx table judges the response
		} else {
			server = append(server, e)
		}
	}

	occ := &Occurrence{
		FlowID: run.FlowID, TraceID: run.TraceID, ReleaseID: run.ReleaseID, SessionID: run.SessionID,
		Screen: run.Screen, FailedSeq: -1, TS: run.Start,
	}

	// 1. Server exception: the deepest one is the first thrown (re-throws sit above it).
	if len(server) > 0 {
		sort.SliceStable(server, func(i, j int) bool { return depth(server[i].SpanID) > depth(server[j].SpanID) })
		e := server[0]
		occ.Kind, occ.ErrorType, occ.Message, occ.ExceptionID, occ.TS = KindError, e.Type, e.Message, e.ExceptionID, e.TS
		occ.Title = title(e.Type, e.Message)
		place(occ, run, e.SpanID)
		svc := e.Service
		if s := byID[e.SpanID]; s != nil {
			svc = s.Service
		}
		frames(occ, e.StacktraceRaw, roots(svc), res)
		occ.Request = requestSummary(run, occ.FailedSeq)
		occ.IssueID = fingerprint(run.ProjectID, KindError, e.Type, frameKey(occ.TopFrame, e.Message), MessageTemplate(e.Message), occ.StepKey)
		return occ
	}

	// 2. Failing response without an exception: deepest failing server span, else the
	// browser's own call when no server span answered it.
	var failing *model.Span
	for i := range spans {
		s := &spans[i]
		if !httpFailure(s, byID, spans) {
			continue
		}
		if failing == nil || depth(s.SpanID) > depth(failing.SpanID) {
			failing = s
		}
	}
	if failing != nil {
		occ.Kind, occ.TS = KindHTTP, failing.Start
		place(occ, run, failing.SpanID)
		status := failing.HTTPStatus
		occ.HTTPStatus = status
		occ.ErrorType = fmt.Sprintf("HTTP %d", status)
		if status == 0 {
			occ.ErrorType = "Ağ hatası"
		}
		occ.Title = fmt.Sprintf("%s → %s", occ.StepTechnical, statusText(status))
		occ.Request = requestSummary(run, occ.FailedSeq)
		occ.Symbolication = "yok"
		occ.IssueID = fingerprint(run.ProjectID, KindHTTP, statusClass(status), occ.StepKey)
		return occ
	}

	// 3. Browser exception (nothing failed on the server).
	if len(browser) > 0 {
		e := browser[0]
		occ.Kind, occ.ErrorType, occ.Message, occ.ExceptionID, occ.TS = KindBrowser, e.Type, e.Message, e.ExceptionID, e.TS
		occ.Title = title(e.Type, e.Message)
		place(occ, run, e.SpanID)
		if occ.StepKey == "" && len(run.Steps) > 0 { // error with no span: the screen step
			first := run.Steps[0]
			occ.StepKey, occ.StepKind, occ.StepTechnical, occ.FailedSeq = first.Key, first.Kind, first.Technical, first.Seq
		}
		frames(occ, e.StacktraceRaw, roots(""), res)
		occ.IssueID = fingerprint(run.ProjectID, KindBrowser, e.Type, frameKey(occ.TopFrame, e.Message), MessageTemplate(e.Message), run.Screen)
		return occ
	}
	return nil
}

func place(o *Occurrence, run flows.Run, spanID string) {
	seq, ok := run.SpanSeq[spanID]
	if !ok || seq < 0 || seq >= len(run.Steps) {
		return
	}
	st := run.Steps[seq]
	o.FailedSeq, o.StepKey, o.StepKind, o.StepTechnical = seq, st.Key, st.Kind, st.Technical
}

func frames(o *Occurrence, stack string, roots symbolicate.Roots, res *symbolicate.Resolver) {
	parsed := symbolicate.ParseStack(stack)
	if len(parsed) == 0 {
		o.Symbolication = "yok: yığın yok"
		return
	}
	o.Frames, o.Symbolication = res.Resolve(parsed, roots)
	for i := range o.Frames {
		if o.Frames[i].InApp {
			f := o.Frames[i]
			o.TopFrame = &f
			return
		}
	}
	if o.Symbolication == "tam" {
		o.Symbolication = "kismi"
	}
}

// frameKey: first in-app frame's file + function, never the line (it moves with every edit).
// The message template is added beside it: two different errors thrown in the same function
// (H6 and H11 in lib/odeme.ts) are different issues.
func frameKey(f *symbolicate.Frame, message string) string {
	if f != nil {
		return f.File + "#" + f.Function
	}
	return MessageTemplate(message)
}

func httpFailure(s *model.Span, byID map[string]*model.Span, all []model.Span) bool {
	if noisyPath(s.HTTPRoute) || noisyPath(s.URLPath) {
		return false
	}
	switch {
	case s.Kind == model.KindServer:
		if screenOnlyStatus[s.HTTPStatus] && !fromScreen(s, byID) {
			return false
		}
		return s.HTTPStatus >= 500 || reportedStatus[s.HTTPStatus]
	case s.Kind == model.KindClient && s.Attrs["lanthra.step"] == "fetch":
		for _, c := range all {
			if c.ParentSpanID == s.SpanID && c.Kind == model.KindServer {
				return false // the server span answered; judge that one
			}
		}
		if s.HTTPStatus == 0 {
			return s.StatusMessage != "AbortError" // G6: aborted requests are not failures
		}
		return s.HTTPStatus >= 500 || reportedStatus[s.HTTPStatus]
	}
	return false
}

// screenOnlyStatus count only when the app's own page made the request (docs/07 §2.2): a script,
// a probe or the address bar asking for a missing, forbidden or login-only address is not a bug in
// the app. 401 joined later: on a real ASP.NET Core app a logged-out probe opened an issue.
var screenOnlyStatus = map[int]bool{401: true, 403: true, 404: true}

// fromScreen: a browser fetch from the app's page sits above the server span.
func fromScreen(s *model.Span, byID map[string]*model.Span) bool {
	for p, n := byID[s.ParentSpanID], 0; p != nil && n < 1000; p, n = byID[p.ParentSpanID], n+1 {
		if p.Kind == model.KindClient && p.Attrs["lanthra.step"] == "fetch" {
			return true
		}
	}
	return false
}

// dataLibrary matches .NET data-access code by type or by the frame that threw.
var dataLibrary = regexp.MustCompile(`^(Npgsql|Microsoft\.EntityFrameworkCore|Microsoft\.Data|System\.Data|MySqlConnector|Oracle\.ManagedDataAccess)\.`)

// stackNames: inner exception types (" ---> Npgsql.NpgsqlException") and frame functions.
var stackNames = regexp.MustCompile(`(?m)(?:---> |^\s*at )([\w.]+)`)

// handledByApp: the exception's request ended in 4xx, so the app caught it and answered on
// purpose, unless it came from the data layer (seen on a real ASP.NET Core app: a database that is down answered 400).
func handledByApp(e model.Exception, byID map[string]*model.Span) bool {
	status := 0
	for s, n := byID[e.SpanID], 0; s != nil && n < 1000; s, n = byID[s.ParentSpanID], n+1 {
		if s.Kind == model.KindServer {
			status = s.HTTPStatus
			break
		}
	}
	if status < 400 || status >= 500 {
		return false
	}
	if dataLibrary.MatchString(e.Type) {
		return false
	}
	// The innermost frames are often the socket or the runtime (System.Net.Sockets under
	// Npgsql), so any inner exception or frame from the data layer counts.
	for _, m := range stackNames.FindAllStringSubmatch(e.StacktraceRaw, -1) {
		if dataLibrary.MatchString(m[1]) {
			return false
		}
	}
	return true
}

var healthPaths = regexp.MustCompile(`^/(health|healthz|ready|readyz|metrics|favicon\.ico)$|^/_next/static/`)

func noisyPath(p string) bool { return p != "" && healthPaths.MatchString(p) }

// noise implements the default ignore rules (docs/07 §13).
func noise(e model.Exception, o Options) bool {
	msg := e.Message
	if e.Type == "AbortError" { // G6
		return true
	}
	if o.Dev && (e.Type == "ChunkLoadError" || strings.Contains(msg, "Failed to fetch dynamically imported module") ||
		strings.Contains(msg, "HMR") || strings.Contains(msg, "[Fast Refresh]")) { // G2
		return true
	}
	if strings.Contains(msg, "ResizeObserver loop") { // known harmless browser message
		return true
	}
	if e.Source == "browser" && e.StacktraceRaw != "" { // G4: only extension frames
		fs := symbolicate.ParseStack(e.StacktraceRaw)
		ext := len(fs) > 0
		for _, f := range fs {
			if !strings.Contains(f.File, "-extension://") {
				ext = false
				break
			}
		}
		if ext {
			return true
		}
	}
	return false
}

func requestSummary(run flows.Run, seq int) map[string]any {
	if seq < 0 || seq >= len(run.Steps) {
		return nil
	}
	// The request step at or above the failing step.
	for s := seq; s >= 0; s = run.Steps[s].Parent {
		st := run.Steps[s]
		if st.Kind == flows.KindRequest {
			return map[string]any{"istek": st.Technical, "durum": st.HTTPStatus, "servis": st.Service}
		}
		if st.Parent < 0 {
			break
		}
	}
	return nil
}

func title(typ, msg string) string {
	t := strings.TrimSpace(typ + ": " + msg)
	if len(t) > 200 {
		t = t[:200]
	}
	return strings.TrimSuffix(t, ":")
}

func statusText(code int) string {
	switch code {
	case 0:
		return "yanıt yok"
	default:
		return fmt.Sprint(code)
	}
}

// statusClass: listed 4xx codes separately, 5xx code by code (docs/05 §6.1).
func statusClass(code int) string {
	if code == 0 {
		return "ag"
	}
	return fmt.Sprint(code)
}

var (
	uuidRe   = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	hexRe    = regexp.MustCompile(`\b[0-9a-fA-F]{16,}\b`)
	quoteRe  = regexp.MustCompile(`"[^"]*"|'[^']*'|“[^”]*”`)
	addrRe   = regexp.MustCompile(`\b\w+://\S+|\[e-posta\]|[\w.+-]+@[\w-]+\.[\w.]+`)
	numberRe = regexp.MustCompile(`\b\d+(\.\d+)?\b`)
)

// MessageTemplate replaces variable parts so equal errors group together (docs/05 §6.1).
// Quoted property names in JS TypeErrors ("reading 'trim'") are kept: they identify the bug.
func MessageTemplate(msg string) string {
	m := uuidRe.ReplaceAllString(msg, "<kimlik>")
	m = hexRe.ReplaceAllString(m, "<kimlik>")
	m = addrRe.ReplaceAllString(m, "<adres>")
	m = quoteRe.ReplaceAllStringFunc(m, func(q string) string {
		if len(q) <= 32 && !strings.ContainsAny(q, " \t") {
			return q // short identifiers like 'trim'
		}
		return "<değer>"
	})
	return numberRe.ReplaceAllString(m, "<sayı>")
}

func fingerprint(project string, parts ...string) string {
	sum := sha256.Sum256([]byte("fp_v1\x00" + project + "\x00" + strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}
