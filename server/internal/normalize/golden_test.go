package normalize

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Golden files (F1.22): raw OTLP bodies recorded from real SDKs (server env
// LANTHRA_DEBUG_DUMP_DIR) live in testdata/<sdk-versions>/; the expected normalized output
// sits next to each as <name>.golden.json. After an intended change, regenerate with:
//
//	go test ./internal/normalize -run Golden -update
//
// Recorded files are never deleted when SDKs change; new versions get a new directory.
var update = flag.Bool("update", false, "rewrite golden files")

type goldenSpan struct {
	Kind       int    `json:"kind"`
	Name       string `json:"name"`
	Status     int    `json:"status,omitempty"`
	Method     string `json:"method,omitempty"`
	Route      string `json:"route,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
	URLPath    string `json:"url_path,omitempty"`
	URLQuery   string `json:"url_query,omitempty"`
	Server     string `json:"server,omitempty"`
	DB         string `json:"db,omitempty"`
	Parent     bool   `json:"has_parent"`
}

type goldenOut struct {
	Services   []string     `json:"services"`
	SpanCount  int          `json:"span_count"`
	Steps      []goldenSpan `json:"steps"` // server and client spans; internal ones only counted
	Exceptions []string     `json:"exceptions"`
}

func TestGolden(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "*", "*.pb"))
	if len(files) == 0 {
		t.Skip("no golden inputs")
	}
	for _, f := range files {
		t.Run(filepath.Base(filepath.Dir(f))+"/"+filepath.Base(f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			req := &coltrace.ExportTraceServiceRequest{}
			if err := proto.Unmarshal(raw, req); err != nil {
				t.Fatal(err)
			}
			b := Traces(req, Options{DefaultProject: "p", DefaultEnv: "yerel", Now: func() time.Time { return time.Unix(0, 0) }})

			out := goldenOut{SpanCount: len(b.Spans)}
			for _, s := range b.Services {
				out.Services = append(out.Services, s.Service+" ("+s.Stack+")")
			}
			spans := b.Spans
			sort.SliceStable(spans, func(i, j int) bool { return spans[i].Start.Before(spans[j].Start) })
			for _, s := range spans {
				if s.Kind == 1 {
					continue
				}
				g := goldenSpan{Kind: s.Kind, Name: s.Name, Status: s.Status, Method: s.HTTPMethod, Route: s.HTTPRoute,
					HTTPStatus: s.HTTPStatus, URLPath: s.URLPath, URLQuery: s.URLQuery, Server: s.ServerAddress,
					Parent: s.ParentSpanID != ""}
				if s.DBSystem != "" {
					g.DB = fmt.Sprintf("%s %s %s", s.DBSystem, s.DBOperation, s.DBCollection)
				}
				out.Steps = append(out.Steps, g)
			}
			for _, e := range b.Exceptions {
				out.Exceptions = append(out.Exceptions, e.Type+": "+e.Message)
			}
			got, _ := json.MarshalIndent(out, "", "  ")
			got = append(got, '\n')

			// No secret or personal value may survive normalization.
			for _, leak := range []string{"@kucukdukkan.test", "eq.", "Bearer "} {
				if strings.Contains(string(got), leak) {
					t.Errorf("normalized output contains %q", leak)
				}
			}

			golden := strings.TrimSuffix(f, ".pb") + ".golden.json"
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden file; run with -update: %v", err)
			}
			if string(want) != string(got) {
				t.Errorf("normalized output differs from %s; run with -update if intended", golden)
			}
		})
	}
}
