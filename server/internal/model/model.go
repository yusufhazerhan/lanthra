// Package model holds Lanthra's normalized records. Ingest produces them, store persists them.
// Field names follow docs/05-veri-modeli.md.
package model

import "time"

// Span kinds (OTLP numbering).
const (
	KindUnspecified = 0
	KindInternal    = 1
	KindServer      = 2
	KindClient      = 3
	KindProducer    = 4
	KindConsumer    = 5
)

// Span statuses (OTLP numbering).
const (
	StatusUnset = 0
	StatusOK    = 1
	StatusError = 2
)

// Span is one normalized span (docs/05 §3.1). Recognized attributes are lifted into fields;
// the rest stay in Attrs after scrubbing.
type Span struct {
	ProjectID     string
	Env           string
	TraceID       string // 32 hex
	SpanID        string // 16 hex
	ParentSpanID  string // empty for roots
	Service       string
	ReleaseID     string
	Name          string
	Kind          int
	Start         time.Time
	DurationUS    int64
	Status        int
	StatusMessage string

	HTTPMethod    string
	HTTPRoute     string
	HTTPStatus    int
	URLPath       string
	URLQuery      string // scrubbed: keys kept, values masked
	ServerAddress string

	DBSystem     string
	DBNamespace  string
	DBCollection string
	DBOperation  string
	DBQuery      string // scrubbed
	DBQueryHash  string

	Attrs      map[string]string
	IngestedAt time.Time
}

// Exception is one error occurrence (docs/05 §3.2), from a span event or a log record.
type Exception struct {
	ExceptionID   string
	ProjectID     string
	Env           string
	Service       string
	TS            time.Time
	TraceID       string
	SpanID        string
	Source        string // span_event, log, browser, http_status
	Type          string
	Message       string
	StacktraceRaw string
	Handled       bool
}

// Batch is what one ingest request produces.
type Batch struct {
	Spans      []Span
	Exceptions []Exception
	Services   []Service
}

// Service is a service seen in incoming data (docs/05 §2.3).
type Service struct {
	ProjectID  string
	Env        string
	Service    string
	Stack      string
	SDKName    string
	SDKVersion string
	LastSeen   time.Time
	AppRoot    string // lanthra.app_root: where the app runs (.next/, source maps)
	RepoRoot   string // lanthra.repo_root: git top level; shown paths are relative to it
	PathMap    string // lanthra.path_map: build path prefixes to repo paths ("/src=backend")
}
