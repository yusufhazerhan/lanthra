package alerts

// Alert settings over HTTP: who gets what, quiet hours, the repeat limit. Anyone in a workspace
// reads the rules and chooses their own e-mail alerts; its admins change the rules and the web
// hooks. {ws} is a workspace's number, 0 for the projects that are in none. All of it needs a
// signed-in session: an agent's token never changes where alerts go.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Register mounts the endpoints. audit records changes in the server's audit log.
func (a *Alerter) Register(mux *http.ServeMux, audit func(r *http.Request, action, target, detail string)) {
	h := &handlers{a: a, audit: audit}
	mux.HandleFunc("GET /api/alerts/{ws}", h.person(h.get))
	mux.HandleFunc("PUT /api/alerts/{ws}/me", h.person(h.setMine))
	mux.HandleFunc("PUT /api/alerts/{ws}/settings", h.admin(h.setSettings))
	mux.HandleFunc("POST /api/alerts/{ws}/channels", h.admin(h.addChannel))
	mux.HandleFunc("DELETE /api/alerts/{ws}/channels/{id}", h.admin(h.deleteChannel))
	mux.HandleFunc("POST /api/alerts/{ws}/channels/{id}/test", h.admin(h.testChannel))
}

type handlers struct {
	a     *Alerter
	audit func(r *http.Request, action, target, detail string)
}

// call is who asks about which workspace.
type call struct {
	ws     int64
	name   string // for the audit log
	email  string
	member bool // e-mail alerts of ws reach them
	admin  bool // may change the rules
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"hata": msg})
}

// resolve finds the workspace and what u may do there. ok=false looks the same for a workspace
// that does not exist and one u is not in.
func (a *Alerter) resolve(ctx context.Context, u store.User, ws int64) (c call, ok bool, err error) {
	list, err := a.o.Store.Workspaces(ctx)
	if err != nil {
		return call{}, false, err
	}
	c = call{ws: ws, name: "-", email: u.Email, member: isMember(list, ws, u), admin: u.Role == auth.RoleAdmin}
	if ws != 0 {
		i := slices.IndexFunc(list, func(w store.Workspace) bool { return w.ID == ws })
		if i < 0 {
			return call{}, false, nil
		}
		c.name = list[i].Name
		c.admin = c.admin || list[i].RoleOf(u.Email) == auth.RoleAdmin
	}
	return c, c.member || c.admin, nil
}

func (h *handlers) person(next func(http.ResponseWriter, *http.Request, call)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.From(r.Context())
		if !ok || p.Via != "session" {
			forbidden(w)
			return
		}
		ws, err := strconv.ParseInt(r.PathValue("ws"), 10, 64)
		if err != nil || ws < 0 {
			fail(w, http.StatusNotFound, "çalışma alanı bulunamadı")
			return
		}
		c, ok, err := h.a.resolve(r.Context(), p.User, ws)
		switch {
		case err != nil:
			fail(w, http.StatusInternalServerError, err.Error())
		case !ok:
			fail(w, http.StatusNotFound, "çalışma alanı bulunamadı")
		default:
			next(w, r, c)
		}
	}
}

func (h *handlers) admin(next func(http.ResponseWriter, *http.Request, call)) http.HandlerFunc {
	return h.person(func(w http.ResponseWriter, r *http.Request, c call) {
		if !c.admin {
			forbidden(w)
			return
		}
		next(w, r, c)
	})
}

func forbidden(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]string{"hata": "bu işlem için yetkin yok", "code": "forbidden"})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "gövde okunamadı")
		return false
	}
	return true
}

// shownChannel is a web hook as the panel sees it: the address without its secret path.
type shownChannel struct {
	ID    int64    `json:"id"`
	Kind  string   `json:"kind"`
	URL   string   `json:"url"`
	Kinds []string `json:"kinds"`
}

func show(c store.AlertChannel) shownChannel {
	return shownChannel{ID: c.ID, Kind: c.Kind, URL: maskURL(c.URL), Kinds: c.Kinds}
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request, c call) {
	ctx, st := r.Context(), h.a.o.Store
	set, err := h.a.settings(ctx, c.ws)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	mine, err := h.a.emailKinds(ctx, c.ws, c.email)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{
		"settings": set, "mine": mine, "kinds": AllKinds, "member": c.member, "admin": c.admin,
		"email_enabled": h.a.o.Mail.Enabled(), "links_enabled": h.a.o.BaseURL != "",
	}
	if c.admin {
		chans, err := st.AlertChannels(ctx, c.ws)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		recent, err := st.RecentAlerts(ctx, c.ws, 20)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		shown := []shownChannel{}
		for _, ch := range chans {
			shown = append(shown, show(ch))
		}
		out["channels"], out["recent"] = shown, recent
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) setMine(w http.ResponseWriter, r *http.Request, c call) {
	var in struct {
		Kinds []string `json:"kinds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !c.member {
		fail(w, http.StatusConflict, "e-posta uyarısı almak için önce bu çalışma alanının üyesi ol")
		return
	}
	kinds, err := cleanKinds(in.Kinds)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.a.o.Store.SetAlertPref(r.Context(), c.ws, c.email, kinds); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (h *handlers) setSettings(w http.ResponseWriter, r *http.Request, c call) {
	var in store.AlertSettings
	if !decode(w, r, &in) {
		return
	}
	if err := validate(in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.a.o.Store.SaveAlertSettings(r.Context(), c.ws, in); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r, "uyari.kurallar", c.name, "")
	writeJSON(w, http.StatusOK, map[string]any{"settings": in})
}

func (h *handlers) addChannel(w http.ResponseWriter, r *http.Request, c call) {
	var in struct {
		Kind  string   `json:"kind"`
		URL   string   `json:"url"`
		Kinds []string `json:"kinds"`
	}
	if !decode(w, r, &in) {
		return
	}
	ch, err := newChannel(in.Kind, in.URL, in.Kinds)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if ch.ID, err = h.a.o.Store.AddAlertChannel(r.Context(), c.ws, ch); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r, "uyari.kanal_eklendi", c.name, ch.Kind+" "+maskURL(ch.URL))
	out := map[string]any{"channel": show(ch)}
	if ch.Kind == ChannelWebhook {
		out["secret"] = ch.Secret // shown once: the receiver checks X-Lanthra-Signature with it
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) channel(w http.ResponseWriter, r *http.Request, c call) (store.AlertChannel, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	chans, err := h.a.o.Store.AlertChannels(r.Context(), c.ws)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return store.AlertChannel{}, false
	}
	for _, ch := range chans {
		if ch.ID == id {
			return ch, true
		}
	}
	fail(w, http.StatusNotFound, "kanal bulunamadı")
	return store.AlertChannel{}, false
}

func (h *handlers) deleteChannel(w http.ResponseWriter, r *http.Request, c call) {
	ch, ok := h.channel(w, r, c)
	if !ok {
		return
	}
	if err := h.a.o.Store.DeleteAlertChannel(r.Context(), c.ws, ch.ID); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r, "uyari.kanal_silindi", c.name, ch.Kind+" "+maskURL(ch.URL))
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (h *handlers) testChannel(w http.ResponseWriter, r *http.Request, c call) {
	ch, ok := h.channel(w, r, c)
	if !ok {
		return
	}
	set, err := h.a.settings(r.Context(), c.ws)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.a.test(r.Context(), c.ws, ch, set.Lang); err != nil {
		fail(w, http.StatusBadGateway, "deneme gönderilemedi: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}
