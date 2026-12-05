// Package normalize turns OTLP spans into Lanthra records (F1.11).
//
// OpenTelemetry semantic conventions renamed HTTP and DB attributes; Next.js 16 + @vercel/otel
// still sends the old names (F0.11). Both are read here and mapped to one
// set of fields, preferring the new name when both are present.
package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/scrub"
)

// Aliases lists, per normalized field, the attribute names to read in priority order
// (new semantic-convention name first). Every row has a test (F1.22).
var Aliases = map[string][]string{
	"http.method":   {"http.request.method", "http.method"},
	"http.status":   {"http.response.status_code", "http.status_code"},
	"http.route":    {"http.route", "next.route"},
	"url.full":      {"url.full", "http.url"},
	"url.path":      {"url.path", "http.target"},
	"url.query":     {"url.query"},
	"server.addr":   {"server.address", "net.peer.name", "http.host", "net.host.name"},
	"db.system":     {"db.system.name", "db.system"},
	"db.namespace":  {"db.namespace", "db.name"},
	"db.collection": {"db.collection.name", "db.sql.table", "db.mongodb.collection"},
	"db.operation":  {"db.operation.name", "db.operation"},
	"db.query":      {"db.query.text", "db.statement"},
}

// consumed are attributes lifted into fields; they are not repeated in Attrs.
var consumed = func() map[string]bool {
	m := map[string]bool{}
	for _, names := range Aliases {
		for _, n := range names {
			m[n] = true
		}
	}
	return m
}()

// Options carries defaults for records that do not say which project/env they belong to.
type Options struct {
	DefaultProject string
	DefaultEnv     string
	// ForceProject: DefaultProject wins over what the data says. Set when an ingest key names the
	// project (server mode), so a key for one project cannot write into another.
	ForceProject bool
	// ForceEnv: DefaultEnv wins too (public browser keys, which anyone can read from a site).
	ForceEnv bool
	// UserSalt makes end-user ids into hashes that only this server can reproduce.
	UserSalt string
	Now      func() time.Time
}

// Traces converts one OTLP export request.
func Traces(req *coltrace.ExportTraceServiceRequest, o Options) model.Batch {
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	ingested := now().UTC()
	var b model.Batch
	seen := map[string]bool{}

	for _, rs := range req.GetResourceSpans() {
		res := attrMap(rs.GetResource().GetAttributes())
		service := first(res, "service.name")
		if service == "" {
			service = "bilinmeyen-servis"
		}
		project := firstOr(o.DefaultProject, res, "lanthra.project")
		if o.ForceProject {
			project = o.DefaultProject
		}
		env := firstOr(o.DefaultEnv, res, "lanthra.env", "deployment.environment.name", "deployment.environment")
		if o.ForceEnv {
			env = o.DefaultEnv
		}
		release := first(res, "lanthra.release", "lanthra.commit", "service.version")
		sampleRate := first(res, "lanthra.sample_rate") // head sampling in the app (F12.8)

		key := project + "\x00" + env + "\x00" + service
		if !seen[key] {
			seen[key] = true
			var scopes []string
			for _, ss := range rs.GetScopeSpans() {
				scopes = append(scopes, ss.GetScope().GetName())
			}
			b.Services = append(b.Services, model.Service{
				ProjectID:  project,
				Env:        env,
				Service:    service,
				Stack:      stackOf(res, scopes),
				SDKName:    first(res, "telemetry.sdk.name"),
				SDKVersion: first(res, "telemetry.sdk.version"),
				LastSeen:   ingested,
				AppRoot:    first(res, "lanthra.app_root"),
				RepoRoot:   first(res, "lanthra.repo_root", "lanthra.repo.root"),
				PathMap:    first(res, "lanthra.path_map"),
			})
		}

		for _, ss := range rs.GetScopeSpans() {
			scope := ss.GetScope().GetName()
			for _, s := range ss.GetSpans() {
				sp, exs := span(s, scope, project, env, service, release, ingested, o)
				if sampleRate != "" {
					sp.Attrs["lanthra.sample_rate"] = sampleRate
				}
				b.Spans = append(b.Spans, sp)
				b.Exceptions = append(b.Exceptions, exs...)
			}
		}
	}
	return b
}

func span(s *tracepb.Span, scope, project, env, service, release string, ingested time.Time, o Options) (model.Span, []model.Exception) {
	a := attrMap(s.GetAttributes())
	start := time.Unix(0, int64(s.GetStartTimeUnixNano())).UTC()
	dur := int64(0)
	if s.GetEndTimeUnixNano() > s.GetStartTimeUnixNano() {
		dur = int64(s.GetEndTimeUnixNano()-s.GetStartTimeUnixNano()) / 1000
	}

	sp := model.Span{
		ProjectID:     project,
		Env:           env,
		TraceID:       hex.EncodeToString(s.GetTraceId()),
		SpanID:        hex.EncodeToString(s.GetSpanId()),
		ParentSpanID:  hex.EncodeToString(s.GetParentSpanId()),
		Service:       service,
		ReleaseID:     release,
		Name:          scrub.Name(s.GetName()),
		Kind:          int(s.GetKind()),
		Start:         start,
		DurationUS:    dur,
		Status:        int(s.GetStatus().GetCode()),
		StatusMessage: scrub.Message(s.GetStatus().GetMessage()),
		HTTPMethod:    strings.ToUpper(pick(a, "http.method")),
		HTTPRoute:     serverRoute(scrub.Route(pick(a, "http.route"))),
		ServerAddress: pick(a, "server.addr"),
		DBSystem:      pick(a, "db.system"),
		DBNamespace:   pick(a, "db.namespace"),
		DBCollection:  pick(a, "db.collection"),
		DBOperation:   pick(a, "db.operation"),
		IngestedAt:    ingested,
	}
	if code, err := strconv.Atoi(pick(a, "http.status")); err == nil {
		sp.HTTPStatus = code
	}

	// URL: prefer explicit path/query, else split the full URL. Values in the query are masked.
	if full := pick(a, "url.full"); full != "" {
		sp.URLPath, sp.URLQuery = scrub.SplitURL(full)
		if sp.ServerAddress == "" {
			sp.ServerAddress = hostOf(full)
		}
	}
	if p := pick(a, "url.path"); p != "" {
		sp.URLPath, sp.URLQuery = scrub.SplitURL(p)
	}
	if q := pick(a, "url.query"); q != "" {
		sp.URLQuery = scrub.Query(q)
	}

	if q := pick(a, "db.query"); q != "" {
		sp.DBQuery = scrub.SQL(q)
		sum := sha256.Sum256([]byte(sp.DBQuery))
		sp.DBQueryHash = hex.EncodeToString(sum[:8])
		// Newer drivers (pg instrumentation 0.7x) send only the query text: take the operation
		// and table from it, so the data step reads "select urunler" instead of "?".
		if sp.DBOperation == "" || sp.DBCollection == "" {
			op, table := sqlTarget(sp.DBQuery)
			if sp.DBOperation == "" {
				sp.DBOperation = op
			}
			if sp.DBCollection == "" {
				sp.DBCollection = table
			}
		}
	}

	supabase(&sp)

	sp.Attrs = map[string]string{"otel.scope": scope}
	for k, v := range a {
		if consumed[k] || scrub.DropAttr(k) {
			continue
		}
		switch {
		case scrub.IPAttr(k):
			sp.Attrs[k] = scrub.IP(v)
		case scrub.UserAttr(k):
			sp.Attrs["enduser.id"] = scrub.UserID(o.UserSalt, v)
		default:
			sp.Attrs[k] = scrub.Text(v)
		}
	}

	var exs []model.Exception
	for _, e := range s.GetEvents() {
		if e.GetName() != "exception" {
			continue
		}
		ea := attrMap(e.GetAttributes())
		ts := time.Unix(0, int64(e.GetTimeUnixNano())).UTC()
		ex := model.Exception{
			ProjectID:     project,
			Env:           env,
			Service:       service,
			TS:            ts,
			TraceID:       sp.TraceID,
			SpanID:        sp.SpanID,
			Source:        "span_event",
			Type:          exceptionType(ea["exception.type"], ea["exception.stacktrace"]),
			Message:       scrub.Message(ea["exception.message"]),
			StacktraceRaw: scrub.Text(truncate(ea["exception.stacktrace"], 32<<10)),
			Handled:       ea["exception.escaped"] == "false",
		}
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d/%s", sp.TraceID, sp.SpanID, ts.UnixNano(), ex.Type)))
		ex.ExceptionID = hex.EncodeToString(sum[:16])
		exs = append(exs, ex)
	}
	return sp, exs
}

// supabase maps PostgREST calls made by supabase-js (seen as plain HTTP client spans) to a
// data step: table, operation. F0.18 finding: no db.* attributes are sent for these.
func supabase(sp *model.Span) {
	if sp.Kind != model.KindClient || sp.DBSystem != "" {
		return
	}
	const prefix = "/rest/v1/"
	if !strings.HasPrefix(sp.URLPath, prefix) {
		return
	}
	table := strings.SplitN(strings.TrimPrefix(sp.URLPath, prefix), "/", 2)[0]
	if table == "" {
		return
	}
	sp.DBSystem = "supabase"
	sp.DBCollection = table
	if strings.HasPrefix(table, "rpc") {
		sp.DBCollection = strings.TrimPrefix(sp.URLPath, prefix)
	}
	switch sp.HTTPMethod {
	case "GET", "HEAD":
		sp.DBOperation = "select"
	case "POST":
		sp.DBOperation = "insert"
		if strings.HasPrefix(table, "rpc") {
			sp.DBOperation = "rpc"
		}
	case "PATCH":
		sp.DBOperation = "update"
	case "PUT":
		sp.DBOperation = "upsert"
	case "DELETE":
		sp.DBOperation = "delete"
	}
}

// stackOf guesses the stack. @vercel/otel sends no telemetry.sdk.* attributes; Next.js is
// recognized by vercel.runtime or the "next.js" instrumentation scope (golden file, F1.22).
func stackOf(res map[string]string, scopes []string) string {
	if s := first(res, "lanthra.stack"); s != "" {
		return s
	}
	for _, sc := range scopes {
		if sc == "next.js" {
			return "next"
		}
	}
	switch {
	case strings.Contains(first(res, "telemetry.sdk.name"), "vercel"), first(res, "next.runtime", "vercel.runtime") != "":
		return "next"
	case first(res, "telemetry.sdk.language") == "webjs":
		return "browser"
	case first(res, "telemetry.sdk.language") == "nodejs":
		return "node"
	case first(res, "telemetry.sdk.language") == "dotnet":
		return "aspnet"
	case first(res, "telemetry.sdk.language") == "java":
		return "spring"
	}
	return "otlp"
}

func pick(a map[string]string, field string) string {
	return first(a, Aliases[field]...)
}

func first(a map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := a[k]; v != "" {
			return v
		}
	}
	return ""
}

func firstOr(def string, a map[string]string, keys ...string) string {
	if v := first(a, keys...); v != "" {
		return v
	}
	return def
}

func hostOf(full string) string {
	rest := full
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndexByte(rest, '@'); i >= 0 {
		rest = rest[i+1:]
	}
	if i := strings.LastIndexByte(rest, ':'); i >= 0 && !strings.Contains(rest[i:], "]") {
		rest = rest[:i]
	}
	return rest
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func attrMap(kvs []*commonpb.KeyValue) map[string]string {
	m := make(map[string]string, len(kvs))
	for _, kv := range kvs {
		m[kv.GetKey()] = anyString(kv.GetValue())
	}
	return m
}

func anyString(v *commonpb.AnyValue) string {
	switch x := v.GetValue().(type) {
	case *commonpb.AnyValue_StringValue:
		return x.StringValue
	case *commonpb.AnyValue_IntValue:
		return strconv.FormatInt(x.IntValue, 10)
	case *commonpb.AnyValue_DoubleValue:
		return strconv.FormatFloat(x.DoubleValue, 'f', -1, 64)
	case *commonpb.AnyValue_BoolValue:
		return strconv.FormatBool(x.BoolValue)
	case *commonpb.AnyValue_ArrayValue:
		parts := make([]string, 0, len(x.ArrayValue.GetValues()))
		for _, e := range x.ArrayValue.GetValues() {
			parts = append(parts, anyString(e))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *commonpb.AnyValue_BytesValue:
		return hex.EncodeToString(x.BytesValue)
	default:
		return ""
	}
}

var stackHead = regexp.MustCompile(`^([A-Za-z_$][\w$.]*)(?: \[([A-Za-z_$][\w$]*)\])?:`)

// exceptionType fixes types that are error codes: Next.js reports err.code as the exception
// type when an error has one ("23505" for a Postgres unique violation, "23" for a DOMException
// timeout). The class name is then taken from the stack's first line ("Error: …",
// "Error [TimeoutError]: …" or "TimeoutError: …").
func exceptionType(typ, stack string) string {
	if typ != "" && !isDigits(typ) {
		return typ
	}
	first := stack
	if i := strings.IndexByte(stack, '\n'); i >= 0 {
		first = stack[:i]
	}
	if m := stackHead.FindStringSubmatch(strings.TrimSpace(first)); m != nil {
		if m[2] != "" {
			return m[2]
		}
		return m[1]
	}
	if typ == "" {
		return "Error"
	}
	return typ
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

var sqlTargetRe = regexp.MustCompile(`(?is)^\s*(?:with\b.*?\)\s*)?(select|insert|update|delete|upsert|merge)\b(?:.*?\b(?:from|into)\s+|\s+)([A-Za-z_][\w$]*(?:\.[A-Za-z_][\w$]*)?|"[^"]+"(?:\."[^"]+")?)`)

// sqlTarget reads the operation and the first table from a (scrubbed) SQL statement.
func sqlTarget(q string) (op, table string) {
	m := sqlTargetRe.FindStringSubmatch(q)
	if m == nil {
		return "", ""
	}
	op = strings.ToLower(m[1])
	table = strings.Trim(m[2], `"`)
	if i := strings.LastIndex(table, "."); i >= 0 && !strings.Contains(table, `"`) {
		table = table[i+1:]
	}
	if op == "update" {
		// "update urunler set ..." matched the table right after the keyword.
		return op, strings.Trim(table, `"`)
	}
	return op, strings.ReplaceAll(table, `"`, "")
}

var aspnetParam = regexp.MustCompile(`\{(\*{0,2})(\w+)(?::[^{}]+)?(\??)\}`)

// serverRoute brings ASP.NET Core route templates to one spelling (docs/04 §4.3): attribute
// routes come without the leading slash ("api/[controller]" → "api/Tenants") while group routes
// have it, and constraints or optional marks ({id:guid}, {id?}) would split one endpoint in two.
func serverRoute(r string) string {
	if r == "" || r == "?" { // "?" is scrub.Route's mark for a rejected value
		return r
	}
	if !strings.HasPrefix(r, "/") {
		r = "/" + r
	}
	return aspnetParam.ReplaceAllStringFunc(r, func(m string) string {
		g := aspnetParam.FindStringSubmatch(m)
		if g[1] != "" {
			return "{" + g[2] + "*}" // catch-all
		}
		return "{" + g[2] + "}"
	})
}
