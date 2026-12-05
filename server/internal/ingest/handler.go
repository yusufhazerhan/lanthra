package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/normalize"
	"github.com/yusufhazerhan/lanthra/server/internal/sourcemaps"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Sink accepts normalized batches. It returns false when it is full (backpressure).
type Sink interface {
	Offer(model.Batch) bool
}

// Counters are the server's own ingest counters (F1.19).
type Counters struct {
	Requests, Spans, Exceptions, Rejected, Malformed atomic.Int64
}

// KeyChecker validates ingest keys (server mode). ok=false with a nil error means no key is needed.
type KeyChecker interface {
	IngestKey(r *http.Request, kind string) (key store.IngestKey, ok bool, err error)
}

// Handler serves /v1/traces, /v1/logs and /v1/metrics.
type Handler struct {
	Sink           Sink
	Normalize      normalize.Options
	MaxBodyBytes   int64
	AllowedOrigins []string // exact origins; empty means only localhost/127.0.0.1 origins
	Log            *slog.Logger
	Counters       *Counters
	// DumpDir, when set, saves every raw /v1/traces body there. Development only: used to
	// record golden files from real SDKs (F1.22). Bodies may contain personal data.
	DumpDir string
	dumpN   atomic.Int64
	// Keys, when set, checks ingest keys; a valid key fixes the project and the default env.
	Keys KeyChecker
	// Maps stores uploaded source maps (POST /ingest/sourcemaps); nil turns uploads off.
	Maps *sourcemaps.Store
	// Quota limits spans per project (nil: no limit). The default is the token bucket in quota.go;
	// A program that embeds the server can plug in per-project limits (docs/04 §15).
	Quota Limiter
}

// overQuota answers 429 when the batch's project is over its quota.
func (h *Handler) overQuota(w http.ResponseWriter, b model.Batch) bool {
	if h.Quota == nil || len(b.Spans) == 0 {
		return false
	}
	if h.Quota.Allow(b.Spans[0].ProjectID, len(b.Spans)) {
		return false
	}
	w.Header().Set("Retry-After", "5")
	http.Error(w, "proje alım kotasını aştı", http.StatusTooManyRequests)
	return true
}

// options returns the normalize options for this request, or writes 401 and returns false.
func (h *Handler) options(w http.ResponseWriter, r *http.Request, kind string) (normalize.Options, bool) {
	o := h.Normalize
	if h.Keys == nil {
		return o, true
	}
	k, ok, err := h.Keys.IngestKey(r, kind)
	if err != nil {
		h.Counters.Rejected.Add(1)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return o, false
	}
	if ok {
		o.DefaultProject, o.DefaultEnv, o.ForceProject = k.Project, k.Env, true
		o.ForceEnv = k.Kind == "public"
	}
	return o, true
}

// Register mounts the OTLP endpoints on mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/traces", h.cors(h.traces))
	mux.HandleFunc("/v1/logs", h.cors(h.logs))
	mux.HandleFunc("/v1/metrics", h.cors(h.metrics))
	mux.HandleFunc("/ingest/browser", h.cors(h.browser))
	mux.HandleFunc("/ingest/browser/", h.cors(h.browser)) // key in the path: sendBeacon cannot set headers
	mux.HandleFunc("POST /ingest/sourcemaps", h.uploadMap)
}

func (h *Handler) traces(w http.ResponseWriter, r *http.Request) {
	h.Counters.Requests.Add(1)
	opts, ok := h.options(w, r, "secret")
	if !ok {
		return
	}
	if h.DumpDir != "" {
		h.dump(r)
	}
	req := &coltrace.ExportTraceServiceRequest{}
	enc, err := Decode(r, req, h.MaxBodyBytes)
	if err != nil {
		h.fail(w, err)
		return
	}
	b := normalize.Traces(req, opts)
	if h.overQuota(w, b) {
		return
	}
	if !h.Sink.Offer(b) {
		h.Counters.Rejected.Add(int64(len(b.Spans)))
		// OTLP: 503 + Retry-After tells exporters to retry later without losing data.
		w.Header().Set("Retry-After", "2")
		http.Error(w, "yazma kuyruğu dolu", http.StatusServiceUnavailable)
		return
	}
	h.Counters.Spans.Add(int64(len(b.Spans)))
	h.Counters.Exceptions.Add(int64(len(b.Exceptions)))
	Reply(w, enc, &coltrace.ExportTraceServiceResponse{})
}

// logs and metrics are accepted and acknowledged; storing them is F1.5/F1.6.
func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.options(w, r, "secret"); !ok {
		return
	}
	req := &collogs.ExportLogsServiceRequest{}
	enc, err := Decode(r, req, h.MaxBodyBytes)
	if err != nil {
		h.fail(w, err)
		return
	}
	Reply(w, enc, &collogs.ExportLogsServiceResponse{})
}

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.options(w, r, "secret"); !ok {
		return
	}
	req := &colmetrics.ExportMetricsServiceRequest{}
	enc, err := Decode(r, req, h.MaxBodyBytes)
	if err != nil {
		h.fail(w, err)
		return
	}
	Reply(w, enc, &colmetrics.ExportMetricsServiceResponse{})
}

// dump copies the raw body to DumpDir and puts it back on the request.
func (h *Handler) dump(r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, h.MaxBodyBytes+1))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return
	}
	ext := ".pb"
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		ext = ".json"
	}
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		ext += ".gz"
	}
	name := filepath.Join(h.DumpDir, fmt.Sprintf("traces-%04d%s", h.dumpN.Add(1), ext))
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		h.Log.Warn("ham gövde kaydedilemedi", "hata", err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	h.Counters.Malformed.Add(1)
	h.Log.Warn("OTLP gövdesi reddedildi", "hata", err)
	if errors.Is(err, ErrTooLarge) {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

// cors allows browsers on local dev origins to send OTLP (F1.9). Only POST and OPTIONS.
func (h *Handler) cors(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			if !h.originAllowed(origin) {
				http.Error(w, "köken izinli değil", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Encoding, X-Lanthra-Key")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPost:
			next(w, r)
		default:
			w.Header().Set("Allow", "POST, OPTIONS")
			http.Error(w, "yalnız POST", http.StatusMethodNotAllowed)
		}
	}
}

func (h *Handler) originAllowed(origin string) bool {
	if len(h.AllowedOrigins) > 0 {
		for _, o := range h.AllowedOrigins {
			if strings.EqualFold(o, origin) {
				return true
			}
		}
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost")
}
