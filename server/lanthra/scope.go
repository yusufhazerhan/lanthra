// Per-project MCP routing and data housekeeping (retention, disk limit, user-id salt).
package lanthra

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/api"
	"github.com/yusufhazerhan/lanthra/server/internal/config"
	"github.com/yusufhazerhan/lanthra/server/internal/mcp"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

var scopeRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// mcpByProject serves MCP for the project and environment in the URL (/mcp?project=x&env=canli),
// defaulting to the server's own. A server with several projects needs this: one agent works on
// one app (docs/12 §13.4). One MCP server instance is kept per scope.
func mcpByProject(st store.Store, cfg config.Config, allowed, canAct func(*http.Request, string) bool) http.Handler {
	var mu sync.Mutex
	handlers := map[string]http.Handler{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project, env := api.RequestProject(r, cfg.Project), r.URL.Query().Get("env")
		if env == "" {
			env = cfg.Env
		}
		if !scopeRe.MatchString(project) || !scopeRe.MatchString(env) {
			http.Error(w, "project ve env küçük harf, rakam, nokta, tire ya da alt çizgi olmalı", http.StatusBadRequest)
			return
		}
		if !allowed(r, project) {
			api.NotFoundProject(w)
			return
		}
		if !canAct(r, project) {
			api.Forbidden(w)
			return
		}
		key := project + "\x00" + env
		mu.Lock()
		h, ok := handlers[key]
		if !ok {
			h = mcp.Handler(mcp.Options{Store: st, Project: project, Env: env, Lang: cfg.Lang, Live: cfg.Server()})
			handlers[key] = h
		}
		mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

// diskLimit deletes the oldest raw data while the database is above maxBytes (F12.22). Flows,
// issues and their history stay; only raw traces go, oldest first, a slice of the window at a
// time. It warns from 80% so the limit is never a surprise.
func diskLimit(ctx context.Context, st store.Store, keep time.Duration, maxBytes int64, log *slog.Logger) {
	if maxBytes <= 0 {
		return
	}
	for step := 1; step <= 8; step++ {
		s, err := st.Stats(ctx)
		if err != nil {
			return
		}
		switch {
		case s.SizeBytes <= maxBytes*8/10:
			return
		case s.SizeBytes <= maxBytes:
			log.Warn("veri klasörü disk sınırına yaklaşıyor", "boyut_mb", s.SizeBytes>>20, "sinir_mb", maxBytes>>20)
			return
		}
		// Drop the oldest eighth of the retention window per step.
		cut := time.Now().Add(-keep + time.Duration(step)*keep/8)
		n, err := st.DeleteBefore(ctx, cut)
		if err != nil {
			log.Warn("disk sınırı temizliği başarısız", "hata", err)
			return
		}
		log.Warn("disk sınırı aşıldı; en eski ham veri silindi", "span", n, "oncesi", cut.Format(time.RFC3339))
	}
}

// loadSalt returns the salt for hashing end-user ids, creating it on first start. It lives next
// to the data so hashes stay the same across restarts, which deletion by user depends on.
func loadSalt(dir string) (string, error) {
	path := filepath.Join(dir, "kullanici-tuzu")
	if b, err := os.ReadFile(path); err == nil && len(b) >= 32 {
		return string(b), nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	salt := hex.EncodeToString(b)
	if err := os.WriteFile(path, []byte(salt), 0o600); err != nil {
		return "", fmt.Errorf("kullanıcı tuzu yazılamadı: %w", err)
	}
	return salt, nil
}

// retention deletes raw data older than the configured window, hourly (F1.17), and older than a
// project's own shorter window when Limits gives one (docs/12 §20).
func retention(ctx context.Context, st store.Store, keep time.Duration, maxBytes int64, limits Limits, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		projectRetention(ctx, st, keep, limits, log)
		n, err := st.DeleteBefore(ctx, time.Now().Add(-keep))
		if err != nil && ctx.Err() == nil {
			log.Warn("saklama temizliği başarısız", "hata", err)
		} else if n > 0 {
			log.Info("eski veri silindi", "span", n)
		}
		diskLimit(ctx, st, keep, maxBytes, log)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// projectRetention applies each project's own window where it is shorter than the server's.
func projectRetention(ctx context.Context, st store.Store, keep time.Duration, limits Limits, log *slog.Logger) {
	if limits == nil {
		return
	}
	list, err := st.Projects(ctx)
	if err != nil {
		log.Warn("proje saklama temizliği: projeler okunamadı", "hata", err)
		return
	}
	for _, p := range list {
		d := limits.Retention(p.Project)
		if d <= 0 || d >= keep {
			continue
		}
		n, err := st.DeleteProjectBefore(ctx, p.Project, time.Now().Add(-d))
		switch {
		case err != nil && ctx.Err() == nil:
			log.Warn("proje saklama temizliği başarısız", "proje", p.Project, "hata", err)
		case n > 0:
			log.Info("projenin eski verisi silindi", "proje", p.Project, "span", n, "saklama_saat", int(d.Hours()))
		}
	}
}
