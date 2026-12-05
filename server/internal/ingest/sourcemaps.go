package ingest

// POST /ingest/sourcemaps?release=<id>&path=<file inside the build folder>.map
// Body: the map. Server mode needs the project's secret key (x-lanthra-key), which also decides
// the project; locally the project comes from ?project= or the server default (F12.16).

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/yusufhazerhan/lanthra/server/internal/sourcemaps"
)

// MaxMapBytes bounds one uploaded map. Large app chunks have maps of a few MB.
const MaxMapBytes = 50 << 20 // docs/12 §10.3

func (h *Handler) uploadMap(w http.ResponseWriter, r *http.Request) {
	if h.Maps == nil {
		http.Error(w, "kaynak haritası yükleme kapalı", http.StatusNotFound)
		return
	}
	opts, ok := h.options(w, r, "secret")
	if !ok {
		return
	}
	q := r.URL.Query()
	project := opts.DefaultProject
	if !opts.ForceProject && q.Get("project") != "" {
		project = q.Get("project")
	}
	release := strings.TrimSpace(q.Get("release"))
	if release == "" {
		release = "latest"
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxMapBytes+1))
	if err != nil {
		http.Error(w, "gövde okunamadı", http.StatusBadRequest)
		return
	}
	if len(data) > MaxMapBytes {
		http.Error(w, "harita çok büyük", http.StatusRequestEntityTooLarge)
		return
	}
	if err := h.Maps.Save(project, release, q.Get("path"), data); err != nil {
		if errors.Is(err, sourcemaps.ErrExists) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		status := http.StatusInternalServerError
		if errors.Is(err, sourcemaps.ErrBadPath) || strings.Contains(err.Error(), "geçersiz") {
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
