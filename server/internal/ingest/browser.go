package ingest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/scrub"
)

// BrowserPayload is what @lanthra/browser sends to /ingest/browser (JSON; sent as text/plain
// so the browser needs no CORS preflight and sendBeacon works).
type BrowserPayload struct {
	Project   string  `json:"project"`
	Service   string  `json:"service"`
	Env       string  `json:"env"`         // same rule as the server package, so both halves of a trace match
	User      string  `json:"user"`        // lanthra.setUser(id); hashed before storage
	Sample    float64 `json:"sample_rate"` // head-sampling rate the page used (0 or 1: none)
	Release   string  `json:"release"`     // deployed version (commit), for maps and "since which release"
	Session   string  `json:"session"`
	UserAgent string  `json:"user_agent"`
	// Mobile apps (@lanthra/react-native, docs/06): the same events, from a phone.
	SDK        string         `json:"sdk"`         // "@lanthra/react-native"; empty: the browser package
	Platform   string         `json:"platform"`    // ios, android
	OSVersion  string         `json:"os_version"`  // the phone's OS version
	AppVersion string         `json:"app_version"` // the app's own version (store version)
	Events     []BrowserEvent `json:"events"`
}

// BrowserEvent is one event; fields depend on Type (action, fetch, error, route, page).
type BrowserEvent struct {
	Type         string  `json:"type"`
	TS           float64 `json:"ts"` // epoch milliseconds
	Dur          float64 `json:"dur"`
	Route        string  `json:"route"`
	Path         string  `json:"path"`
	TraceID      string  `json:"trace_id"`
	SpanID       string  `json:"span_id"`
	ParentSpanID string  `json:"parent_span_id"`
	Label        string  `json:"label"`
	Target       string  `json:"target"`
	Method       string  `json:"method"`
	URL          string  `json:"url"`
	Status       int     `json:"status"`
	Error        string  `json:"error"`
	Name         string  `json:"name"`
	Message      string  `json:"message"`
	Stack        string  `json:"stack"`
	Handled      bool    `json:"handled"`
	From         string  `json:"from"`
	TTFB         float64 `json:"ttfb"`
}

const maxBrowserEvents = 1000

var (
	trace32 = regexp.MustCompile(`^[0-9a-f]{32}$`)
	span16  = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

func (h *Handler) browser(w http.ResponseWriter, r *http.Request) {
	h.Counters.Requests.Add(1)
	opts, ok := h.options(w, r, "public")
	if !ok {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		h.fail(w, ErrTooLarge)
		return
	}
	var p BrowserPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		h.fail(w, fmt.Errorf("json: %w", err))
		return
	}
	p.User = scrub.UserID(opts.UserSalt, clean(p.User, 256))
	if opts.ForceEnv {
		p.Env = "" // the public key decides the environment, not the payload
	}
	if opts.ForceProject {
		p.Project = opts.DefaultProject // the key decides, not the (public, forgeable) payload
	}
	b := BrowserBatch(p, opts.DefaultProject, opts.DefaultEnv, time.Now().UTC())
	if h.overQuota(w, b) {
		return
	}
	if !h.Sink.Offer(b) {
		h.Counters.Rejected.Add(int64(len(b.Spans)))
		w.Header().Set("Retry-After", "2")
		http.Error(w, "yazma kuyruğu dolu", http.StatusServiceUnavailable)
		return
	}
	h.Counters.Spans.Add(int64(len(b.Spans)))
	h.Counters.Exceptions.Add(int64(len(b.Exceptions)))
	w.WriteHeader(http.StatusNoContent)
}

// BrowserBatch turns a browser payload into spans and exceptions so a click, the server
// request it caused and the data it touched share one trace.
func BrowserBatch(p BrowserPayload, defaultProject, env string, ingested time.Time) model.Batch {
	if e := clean(p.Env, 32); e != "" {
		env = e
	}
	project := clean(p.Project, 64)
	if project == "" {
		project = defaultProject
	}
	service := scrub.Route(clean(p.Service, 64))
	if service == "" {
		service = project + "-browser"
	}
	// A phone is the client side like a browser is: same stack, same issue rules; the SDK and
	// platform tell them apart.
	sdk, platform := "@lanthra/browser", ""
	if p.SDK == "@lanthra/react-native" {
		sdk = p.SDK
		platform = clean(strings.ToLower(p.Platform), 16)
		if p.Service == "" {
			service = project + "-mobile"
		}
	}
	b := model.Batch{Services: []model.Service{{
		ProjectID: project, Env: env, Service: service, Stack: "browser", SDKName: sdk, LastSeen: ingested,
	}}}
	session := clean(p.Session, 32)

	events := p.Events
	if len(events) > maxBrowserEvents {
		events = events[:maxBrowserEvents]
	}
	for _, e := range events {
		start := msTime(e.TS)
		if start.IsZero() {
			continue
		}
		sp := model.Span{
			ProjectID: project, Env: env, Service: service, Start: start, DurationUS: usDur(e.Dur),
			TraceID: idOr(e.TraceID, trace32, 16), SpanID: idOr(e.SpanID, span16, 8),
			Attrs: map[string]string{
				"otel.scope":       sdk,
				"lanthra.screen":   scrub.Route(clean(e.Route, 256)),
				"lanthra.session":  session,
				"lanthra.step":     e.Type,
				"lanthra.url.path": scrub.Path(pathOnly(e.Path)),
			},
			IngestedAt: ingested,
		}
		if p.User != "" {
			sp.Attrs["enduser.id"] = p.User // already hashed by the handler
		}
		if platform != "" {
			sp.Attrs["os.type"] = platform
			if v := scrub.Text(clean(p.OSVersion, 32)); v != "" {
				sp.Attrs["os.version"] = v
			}
			if v := scrub.Text(clean(p.AppVersion, 32)); v != "" {
				sp.Attrs["service.version"] = v
			}
		}
		sp.ReleaseID = clean(p.Release, 64)
		if p.Sample > 0 && p.Sample < 1 {
			sp.Attrs["lanthra.sample_rate"] = strconv.FormatFloat(p.Sample, 'g', 4, 64)
		}
		switch e.Type {
		case "action":
			sp.Kind = model.KindInternal
			label := scrub.Text(clean(e.Label, 80))
			sp.Name = label
			sp.Attrs["lanthra.action.label"] = label
			sp.Attrs["lanthra.action.target"] = scrub.Text(clean(e.Target, 64))
		case "page":
			sp.Kind = model.KindInternal
			sp.Name = "Sayfa yükü " + scrub.Route(clean(e.Route, 256))
			sp.Attrs["lanthra.page.ttfb_ms"] = strconv.FormatFloat(math.Round(e.TTFB), 'f', 0, 64)
		case "route":
			sp.Kind = model.KindInternal
			sp.Name = "Ekran " + scrub.Route(clean(e.Route, 256))
			sp.Attrs["lanthra.route.from"] = scrub.Route(clean(e.From, 256))
		case "fetch":
			sp.Kind = model.KindClient
			if span16.MatchString(e.ParentSpanID) {
				sp.ParentSpanID = e.ParentSpanID
			}
			sp.HTTPMethod = strings.ToUpper(clean(e.Method, 10))
			sp.URLPath, sp.URLQuery = scrub.SplitURL(e.URL)
			sp.ServerAddress = hostOf(e.URL)
			sp.HTTPStatus = e.Status
			sp.Name = scrub.Name(fmt.Sprintf("fetch %s %s", sp.HTTPMethod, sp.URLPath))
			if e.Status == 0 || e.Status >= 500 {
				sp.Status = model.StatusError
				sp.StatusMessage = scrub.Message(clean(e.Error, 64))
			}
		case "error":
			ex := model.Exception{
				ProjectID: project, Env: env, Service: service, TS: start, Source: "browser",
				Type: scrub.Text(clean(e.Name, 128)), Message: scrub.Message(clean(e.Message, 2048)),
				StacktraceRaw: scrub.Text(clean(e.Stack, 32<<10)), Handled: e.Handled,
			}
			if trace32.MatchString(e.TraceID) {
				ex.TraceID = e.TraceID
				if span16.MatchString(e.SpanID) {
					ex.SpanID = e.SpanID
				}
			}
			sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%f/%s/%s", session, ex.TraceID, e.TS, ex.Type, ex.Message)))
			ex.ExceptionID = hex.EncodeToString(sum[:16])
			b.Exceptions = append(b.Exceptions, ex)
			continue
		default:
			continue
		}
		b.Spans = append(b.Spans, sp)
	}
	return b
}

func msTime(ms float64) time.Time {
	if ms <= 0 || math.IsNaN(ms) || math.IsInf(ms, 0) {
		return time.Time{}
	}
	return time.UnixMicro(int64(ms * 1000)).UTC()
}

func usDur(ms float64) int64 {
	if ms <= 0 || math.IsNaN(ms) || math.IsInf(ms, 0) {
		return 0
	}
	return int64(ms * 1000)
}

func idOr(id string, re *regexp.Regexp, n int) string {
	if re.MatchString(id) {
		return id
	}
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clean(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		s = s[:max]
	}
	return s
}

func pathOnly(p string) string {
	p, _ = scrub.SplitURL(clean(p, 512))
	return p
}

func hostOf(raw string) string {
	i := strings.Index(raw, "://")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.LastIndexByte(rest, ':'); j >= 0 && !strings.Contains(rest[j:], "]") {
		rest = rest[:j]
	}
	return rest
}
