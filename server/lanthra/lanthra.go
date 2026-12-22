// Package lanthra assembles the Lanthra server from its parts and is the narrow, stable surface
// other Go code builds on: the command (cmd/lanthra) and any program that embeds the server use the
// same New and Run, so nobody has to fork the server (docs/04 §15).
package lanthra

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/alerts"
	"github.com/yusufhazerhan/lanthra/server/internal/api"
	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/config"
	"github.com/yusufhazerhan/lanthra/server/internal/flows/engine"
	"github.com/yusufhazerhan/lanthra/server/internal/ingest"
	"github.com/yusufhazerhan/lanthra/server/internal/normalize"
	"github.com/yusufhazerhan/lanthra/server/internal/sourcemaps"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
	"github.com/yusufhazerhan/lanthra/server/internal/web"
	"github.com/yusufhazerhan/lanthra/server/internal/workspaces"
)

// Version is the server version, set at build time on internal/api.Version.
func Version() string { return api.Version }

// Config is the server configuration (environment variables, docs/04 §9.2).
type Config = config.Config

// LoadConfig reads the configuration from the environment.
func LoadConfig() (Config, error) { return config.Load() }

// Options configure New.
type Options struct {
	Config Config
	// Log receives the server's own log; nil writes text to stderr.
	Log *slog.Logger

	// Extension points (extend.go). nil keeps the open server's behaviour.
	Identity Identity
	// Members makes roles per project on top of the built-in accounts. It cannot be combined
	// with a custom Identity, which decides access itself. Either one replaces the built-in
	// workspaces and, with them, the built-in alerts.
	Members  Members
	Projects ProjectResolver
	Events   EventListener
	Quota    Quota
	Limits   Limits
	// Links are extra pages in the panel's navigation (server mode, signed in).
	Links []Link
	// Routes adds HTTP routes to the main port, behind Identity.Wrap and before the panel's
	// catch-all. A pattern that clashes with a built-in route panics, as http.ServeMux does.
	Routes func(mux *http.ServeMux)

	alertBackoff []time.Duration // shorter waits between tries, in tests
}

// Server is an assembled Lanthra server. Handler serves it; Start runs its background work;
// Run does both and listens on the configured ports.
type Server struct {
	cfg   Config
	opts  Options
	log   *slog.Logger
	st    *store.SQLite
	queue *store.Queue
	ing   *ingest.Handler
	auth  *auth.Service
	maps  *sourcemaps.Store
	quota *ingest.Quota // the built-in quota, for its counter
	id    Identity
	// Built-in workspaces and alerts; nil in local mode and when Options brings its own access.
	access *workspaces.Access
	alerts *alerts.Alerter
	events *events // nil without a listener

	handler   http.Handler
	setupCode string
	schema    int

	stopQueue context.CancelFunc
	startOnce sync.Once
	closeOnce sync.Once
	closeErr  error
}

// New opens the store and wires every part. Close releases it.
func New(ctx context.Context, o Options) (*Server, error) {
	if o.Identity != nil && o.Members != nil {
		return nil, errors.New("lanthra: Identity ve Members birlikte verilemez; Members yerleşik hesaplarla çalışır")
	}
	if o.Members != nil && !o.Config.Server() {
		return nil, errors.New("lanthra: Members yalnız sunucu kipinde (LANTHRA_MODE=server) çalışır; yerel kipte hesap yok")
	}
	cfg := o.Config
	log := o.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	st, err := store.OpenSQLite(ctx, cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("depolama açılamadı (%s): %w", cfg.DataDir, err)
	}
	st.Live = cfg.Server() // a server-mode install watches a live app: fixes count once deployed
	s := &Server{cfg: cfg, opts: o, log: log, st: st}
	s.schema, _ = st.SchemaVersion(ctx)

	queueCtx, stopQueue := context.WithCancel(context.Background())
	s.stopQueue = stopQueue
	s.queue = store.NewQueue(st, cfg.QueueBatches, log)
	s.queue.Start(queueCtx)
	var listeners listeners
	if o.Events != nil {
		listeners = append(listeners, o.Events)
	}
	if cfg.Server() && o.Identity == nil && o.Members == nil {
		s.access = &workspaces.Access{Store: st, Default: cfg.Project, Log: log}
		s.alerts = alerts.New(alerts.Options{
			Store: st, BaseURL: cfg.PublicURL, Lang: cfg.Lang, Log: log, AllowPrivate: cfg.AlertAllowPrivate,
			Mail:    alerts.SMTP{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom},
			Backoff: o.alertBackoff,
		})
		listeners = append(listeners, alertListener{s.alerts})
	}
	if len(listeners) > 0 {
		s.events = newEvents(listeners, log, st)
		st.OnIssueChange(s.events.offer)
		go s.events.run(queueCtx)
	}

	if err := s.wire(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) wire(ctx context.Context) error {
	cfg, log := s.cfg, s.log
	salt, err := loadSalt(cfg.DataDir)
	if err != nil {
		return err
	}
	s.maps = &sourcemaps.Store{Dir: filepath.Join(cfg.DataDir, "sourcemaps")}
	counters := &ingest.Counters{}
	s.ing = &ingest.Handler{
		Sink:           s.queue,
		Normalize:      normalize.Options{DefaultProject: cfg.Project, DefaultEnv: cfg.Env, UserSalt: salt},
		MaxBodyBytes:   cfg.MaxBodyBytes,
		AllowedOrigins: cfg.AllowedOrigins,
		Log:            log,
		Counters:       counters,
		DumpDir:        cfg.DebugDumpDir,
		Maps:           s.maps,
	}
	s.quota = &ingest.Quota{PerSecond: float64(cfg.ProjectSpansPerSec)}
	s.ing.Quota = s.quota
	if s.opts.Quota != nil {
		s.ing.Quota = bothQuota{builtin: s.quota, extra: s.opts.Quota}
	}
	if cfg.DebugDumpDir != "" {
		if err := os.MkdirAll(cfg.DebugDumpDir, 0o700); err != nil {
			return err
		}
		log.Warn("ham OTLP gövdeleri kaydediliyor (yalnız geliştirme; kişisel veri içerebilir)", "klasor", cfg.DebugDumpDir)
	}
	s.auth = &auth.Service{Store: s.st, Enabled: cfg.Server(), Log: log, TrustedProxies: cfg.TrustedProxies, DefaultEnv: cfg.Env, AllowedHosts: cfg.AllowedHosts}
	members := s.opts.Members
	if s.access != nil {
		members = s.access
		s.auth.PerProject = s.access.Active
	}
	if members != nil {
		s.auth.ProjectRole = members.Role
	}
	s.auth.Links = s.opts.Links
	s.setupCode, err = s.auth.Start(ctx)
	if err != nil {
		return fmt.Errorf("hesaplar okunamadı: %w", err)
	}
	builtin := builtinIdentity{svc: s.auth}
	s.id = builtin
	if s.opts.Identity != nil {
		s.id = s.opts.Identity
	}
	switch {
	case s.opts.Projects != nil:
		s.ing.Keys = resolverKeys{p: s.opts.Projects}
	case cfg.Server():
		s.ing.Keys = resolverKeys{p: builtin} // ingest needs a project key
	}
	activity := &api.Activity{}
	a := &api.API{
		Store: s.st, QueueFill: s.queue.Fill, Counters: counters, SchemaVersion: s.schema,
		Project: cfg.Project, Env: cfg.Env, Lang: cfg.Lang, Started: time.Now(),
		Activity:      activity,
		Audit:         s.auth.Audit,
		UserSalt:      salt,
		Maps:          s.maps,
		QuotaRejected: func() int64 { return s.quota.Rejected.Load() },
		ServerMode:    cfg.Server(),
		CanAccess:     s.id.CanAccess,
	}
	if l := s.opts.Limits; l != nil {
		a.Sampling = func(project string) bool { r := l.SampleRate(project); return r > 0 && r < 1 }
	}
	if s.alerts != nil {
		a.AlertOutcomes = s.st.AlertOutcomes
	}
	if m := members; m != nil {
		a.CanAct = builtin.canAct
		a.MoreProjects = func(r *http.Request) []string {
			if u, _, ok := Caller(r); ok {
				return m.Projects(r.Context(), u)
			}
			return nil
		}
		a.RoleIn = func(r *http.Request, project string) string {
			// The panel takes a role on a project to mean that roles are per project.
			if s.access != nil && !s.access.Active(r.Context()) {
				return ""
			}
			if u, _, ok := Caller(r); ok {
				return m.Role(r.Context(), u, project)
			}
			return ""
		}
	}

	mux := http.NewServeMux()
	s.ing.Register(mux)
	if s.opts.Identity == nil {
		s.auth.Register(mux) // a custom Identity brings its own account routes
	}
	if s.access != nil {
		(&workspaces.API{Store: s.st, Audit: s.auth.Audit}).Register(mux)
		s.alerts.Register(mux, s.auth.Audit)
	}
	a.Register(mux)
	canAct := func(*http.Request, string) bool { return true }
	if members != nil {
		canAct = builtin.canAct
	}
	mux.Handle("/mcp", activity.TrackMCP(mcpByProject(s.st, cfg, s.id.CanAccess, canAct)))
	if s.opts.Routes != nil {
		s.opts.Routes(mux)
	}
	mux.Handle("/", web.Handler()) // the panel; more specific routes above win
	s.handler = s.id.Wrap(mux)
	return nil
}

// SetupCode is the one-time code that creates the first admin account, while no account exists
// (server mode; "" otherwise). Run logs it; code that serves Handler itself can show it.
func (s *Server) SetupCode() string { return s.auth.SetupCode() }

// Audit records an action in the server's audit log (server mode): who did it is taken from r.
// Code added with Options.Routes uses it for its own actions.
func (s *Server) Audit(r *http.Request, action, target, detail string) {
	s.auth.Audit(r, action, target, detail)
}

// Sessions counts the distinct sessions project's runs came from in [from, to), in every
// environment. Raw data older than the retention window is gone, so ask about recent days.
func (s *Server) Sessions(ctx context.Context, project string, from, to time.Time) (int, error) {
	return s.st.SessionsBetween(ctx, project, from, to)
}

// ClientIP is the caller's address: X-Forwarded-For is believed only from a trusted proxy
// (LANTHRA_TRUSTED_PROXIES), so code added with Options.Routes can rate-limit public endpoints.
func (s *Server) ClientIP(r *http.Request) string { return s.auth.ClientIP(r) }

// Handler serves the panel, API, MCP and ingest on one port.
func (s *Server) Handler() http.Handler { return s.handler }

// Start runs the background work (flow and issue engine, retention) until ctx is done. It is
// safe to call more than once; only the first call starts anything.
func (s *Server) Start(ctx context.Context) {
	s.startOnce.Do(func() {
		cfg := s.cfg
		go retention(ctx, s.st, cfg.Retention, int64(cfg.MaxDiskMB)<<20, s.opts.Limits, s.log)
		e := &engine.Engine{Store: s.st, Log: s.log, Uploads: s.maps, Sampling: engine.Sampling{
			Enabled: cfg.Sampling, BaseRate: cfg.SampleBaseRate, Floor: cfg.SampleFloor,
			SlowUS: int64(cfg.SlowMS) * 1000,
		}}
		if l := s.opts.Limits; l != nil {
			e.Sampling.Rate = l.SampleRate
		}
		if cfg.Sampling {
			s.log.Info("kuyruk örnekleme açık: hatalı, yavaş, yeni ve doğrulama bekleyen izler hep tutulur",
				"temel_oran", cfg.SampleBaseRate, "saatlik_taban", cfg.SampleFloor, "yavas_ms", cfg.SlowMS)
		}
		go e.Run(ctx)
	})
}

// Run listens on the configured ports and runs the background work until ctx is done, then
// shuts down and closes the store.
func (s *Server) Run(ctx context.Context) error {
	defer s.Close()
	cfg := s.cfg
	loopback := cfg.Bind == "127.0.0.1" || cfg.Bind == "localhost" || cfg.Bind == "::1"
	inContainer := os.Getenv("LANTHRA_IN_CONTAINER") == "1"
	if !cfg.Server() && !loopback && !inContainer {
		// F12 acceptance: an install reachable from other machines does not start unprotected.
		return fmt.Errorf("yerel kipte Lanthra yalnız 127.0.0.1'de dinler (LANTHRA_BIND=%s). Başka makinelere açmak için LANTHRA_MODE=server kullan: giriş, alım anahtarları ve denetim kaydı açılır", cfg.Bind)
	}
	servers := []*http.Server{newServer(cfg.Bind, cfg.Port, s.handler)}
	if cfg.OTLPPort != 0 && cfg.OTLPPort != cfg.Port {
		otlp := http.NewServeMux()
		s.ing.Register(otlp) // same handler on the standard OTLP port (F1.8)
		servers = append(servers, newServer(cfg.Bind, cfg.OTLPPort, otlp))
	}
	errc := make(chan error, len(servers))
	for _, srv := range servers {
		ln, err := net.Listen("tcp", srv.Addr)
		if err != nil {
			return fmt.Errorf("%s dinlenemedi (başka bir süreç kullanıyor olabilir): %w", srv.Addr, err)
		}
		go func(srv *http.Server, ln net.Listener) {
			serve := func() error { return srv.Serve(ln) }
			if cfg.TLSCert != "" {
				serve = func() error { return srv.ServeTLS(ln, cfg.TLSCert, cfg.TLSKey) }
			}
			if err := serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}(srv, ln)
	}
	s.log.Info("lanthra hazır",
		"surum", api.Version, "kip", cfg.Mode, "panel", scheme(cfg)+"://"+servers[0].Addr, "otlp", otlpAddr(cfg),
		"veri", cfg.DataDir, "proje", cfg.Project, "ortam", cfg.Env, "sema", s.schema)
	switch {
	case cfg.Server():
		if cfg.TLSCert == "" && !loopback {
			s.log.Info("sunucu kipi: TLS'i önündeki ters vekil sonlandırmalı (docs/12 §5); LANTHRA_TRUSTED_PROXIES vekilin adresini içermeli")
		}
		if s.setupCode != "" {
			s.log.Warn("henüz hesap yok: paneli aç ve ilk yönetici hesabını bu tek kullanımlık kodla oluştur", "kurulum_kodu", s.setupCode)
		}
	case loopback:
	case inContainer:
		s.log.Info("konteyner içinde bütün arayüzlerde dinleniyor; portları ana makinede yalnız 127.0.0.1'e yayımla (-p 127.0.0.1:4400:4400)")
	}

	workCtx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	s.Start(workCtx)

	var err error
	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	s.log.Info("kapanıyor")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(sctx)
	}
	return err
}

// Close drains pending writes and closes the store. Background work started with Start must be
// stopped (its context cancelled) first.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.stopQueue()
		s.queue.Wait() // drain pending writes before closing the store
		if s.events != nil {
			s.events.wait(5 * time.Second) // the event being handled may still write
		}
		if s.alerts != nil {
			s.alerts.Close()
		}
		s.closeErr = s.st.Close()
	})
	return s.closeErr
}

func newServer(bind string, port int, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              net.JoinHostPort(bind, strconv.Itoa(port)),
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

func scheme(cfg Config) string {
	if cfg.TLSCert != "" {
		return "https"
	}
	return "http"
}

func otlpAddr(cfg Config) string {
	if cfg.OTLPPort == 0 {
		return "kapalı"
	}
	return scheme(cfg) + "://" + net.JoinHostPort(cfg.Bind, strconv.Itoa(cfg.OTLPPort))
}
