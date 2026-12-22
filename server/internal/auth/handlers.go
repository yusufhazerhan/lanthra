package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Register mounts the auth endpoints. In local mode only /api/auth/state answers (mode "local").
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/state", s.state)
	if s == nil || !s.Enabled {
		return
	}
	mux.HandleFunc("POST /api/auth/setup", s.setup)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("POST /api/auth/password", s.password)
	mux.HandleFunc("GET /api/tokens", s.tokenList)
	mux.HandleFunc("POST /api/tokens", s.tokenCreate)
	mux.HandleFunc("DELETE /api/tokens/{id}", s.tokenRevoke)
	mux.HandleFunc("GET /api/keys", s.keyList)
	mux.HandleFunc("POST /api/keys", s.keyCreate)
	mux.HandleFunc("POST /api/keys/{id}/revoke", s.keyRevoke)
	mux.HandleFunc("GET /api/users", s.userList)
	mux.HandleFunc("POST /api/users", s.userCreate)
	mux.HandleFunc("PATCH /api/users/{id}", s.userUpdate)
	mux.HandleFunc("GET /api/audit", s.auditList)
}

// Link is an extra page in the panel's navigation; Label is English, LabelTR Turkish.
type Link struct {
	Href    string `json:"href"`
	Label   string `json:"label"`
	LabelTR string `json:"label_tr"`
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v)
}

func bad(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"hata": msg})
}

func (s *Service) state(w http.ResponseWriter, r *http.Request) {
	if s == nil || !s.Enabled {
		writeJSON(w, http.StatusOK, map[string]any{"mode": "local"})
		return
	}
	out := map[string]any{"mode": "server"}
	s.mu.Lock()
	out["needs_setup"] = s.setupCode != ""
	s.mu.Unlock()
	if p, ok := s.identify(r); ok {
		out["user"] = p.User
		if len(s.Links) > 0 {
			out["links"] = s.Links
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	plain, hash, _ := NewSecret("")
	if err := s.Store.CreateSession(r.Context(), hash, u.ID, s.ClientIP(r)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: plain, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(SessionAbsolute.Seconds()),
	})
	return nil
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && len(e) <= 254
}

// setup creates the first admin with the one-time code from the log.
func (s *Service) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Email, Name, Password string }
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	ip := s.ClientIP(r)
	if s.ipBlocked(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"hata": "çok fazla deneme; biraz sonra yeniden dene"})
		return
	}
	if !s.checkSetupCode(in.Code) {
		s.ipFailed(ip)
		writeJSON(w, http.StatusForbidden, map[string]string{"hata": "kurulum kodu yanlış ya da kullanılmış", "code": "bad_code"})
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	if !validEmail(in.Email) {
		bad(w, "geçerli bir e-posta gir")
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		bad(w, err.Error())
		return
	}
	u, err := s.Store.CreateUser(r.Context(), in.Email, strings.TrimSpace(in.Name), hash, RoleAdmin)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.clearSetupCode()
	p := Principal{User: u, Via: "session"}
	s.audit(r, &p, "kurulum.ilk_yonetici", u.Email, "")
	if err := s.startSession(w, r, u); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	ip := s.ClientIP(r)
	if s.ipBlocked(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"hata": "çok fazla başarısız deneme; 15 dakika sonra yeniden dene", "code": "rate_limited"})
		return
	}
	ctx := r.Context()
	u, err := s.Store.UserByEmail(ctx, strings.TrimSpace(in.Email))
	found := err == nil
	ok := VerifyPassword(u.PassHash, in.Password) && found // always hash, found or not
	now := time.Now()
	fail := func(code int, msg, reason string) {
		s.ipFailed(ip)
		var pp *Principal
		if found {
			pp = &Principal{User: u}
		}
		s.audit(r, pp, "giris.basarisiz", strings.TrimSpace(in.Email), reason)
		writeJSON(w, code, map[string]string{"hata": msg, "code": "bad_login"})
	}
	pair := pairKey(in.Email, ip)
	switch {
	case s.pairLocked(pair) || (found && now.Before(u.LockedUntil)):
		fail(http.StatusTooManyRequests, "hesap geçici olarak kilitli; biraz sonra yeniden dene", "kilitli")
		return
	case !ok:
		s.ipFailed(pair) // per account and caller
		if found {
			// Account-wide lock only for a distributed attack (many callers); one caller is
			// stopped by the per-caller lock above without locking the owner out.
			var lock time.Time
			if u.Failed+1 >= globalLockAfter {
				lock = now.Add(lockFor)
			}
			_ = s.Store.RecordLogin(ctx, u.ID, false, lock)
		}
		fail(http.StatusUnauthorized, "e-posta ya da parola yanlış", "parola")
		return
	case u.Disabled:
		fail(http.StatusUnauthorized, "e-posta ya da parola yanlış", "devre_disi")
		return
	}
	_ = s.Store.RecordLogin(ctx, u.ID, true, time.Time{})
	if err := s.startSession(w, r, u); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	p := Principal{User: u, Via: "session"}
	s.audit(r, &p, "giris", u.Email, "")
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		if !s.sameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"hata": "başka bir siteden gelen istek reddedildi"})
			return
		}
		_ = s.Store.DeleteSession(r.Context(), Hash(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{})
}

// password changes the signed-in user's own password.
func (s *Service) password(w http.ResponseWriter, r *http.Request) {
	p, ok := s.identify(r)
	if !ok || p.Via != "session" || !s.sameOrigin(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"hata": "giriş gerekli"})
		return
	}
	var in struct{ Current, New string }
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	u, err := s.Store.UserByID(r.Context(), p.User.ID)
	if err != nil || !VerifyPassword(u.PassHash, in.Current) {
		s.audit(r, &p, "parola.degisim_basarisiz", u.Email, "")
		writeJSON(w, http.StatusForbidden, map[string]string{"hata": "mevcut parola yanlış"})
		return
	}
	hash, err := HashPassword(in.New)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if err := s.Store.SetPassword(r.Context(), u.ID, hash); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.audit(r, &p, "parola.degisti", u.Email, "")
	_ = s.startSession(w, r, u) // SetPassword ended all sessions, including this one
	writeJSON(w, http.StatusOK, map[string]any{})
}

// ---------------------------------------------------------------- tokens

func (s *Service) tokenList(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	list, err := s.Store.Tokens(r.Context(), p.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	if list == nil {
		list = []store.Token{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
}

func (s *Service) tokenCreate(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	if p.Via == "token" {
		writeJSON(w, http.StatusForbidden, map[string]string{"hata": "belirteç başka belirteç üretemez; panelden üret"})
		return
	}
	var in struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
		Days  int    `json:"days"`
	}
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		bad(w, "belirtece 1-80 karakterlik bir ad ver")
		return
	}
	if in.Scope != "read" && in.Scope != "write" {
		bad(w, `kapsam "read" ya da "write" olmalı`)
		return
	}
	// Under per-project roles a server-wide viewer may still act in a project of their own; the
	// token never does more than its owner in each project.
	if in.Scope == "write" && roleLevel(p.User.Role) < LevelWrite && !s.perProject(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"hata": "rolün yazma kapsamına izin vermiyor"})
		return
	}
	if in.Days < 0 || in.Days > 366 {
		bad(w, "süre 0-366 gün olmalı (0: süresiz)")
		return
	}
	var expires time.Time
	if in.Days > 0 {
		expires = time.Now().Add(time.Duration(in.Days) * 24 * time.Hour)
	}
	plain, hash, display := NewSecret(PrefixToken)
	t, err := s.Store.CreateToken(r.Context(), hash, display, p.User.ID, in.Name, in.Scope, expires)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.audit(r, &p, "belirtec.uretildi", t.Name, t.Scope)
	writeJSON(w, http.StatusOK, map[string]any{"token": t, "secret": plain})
}

func (s *Service) tokenRevoke(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	owner := p.User.ID
	if p.Level() >= LevelAdmin {
		owner = 0 // admins can revoke anyone's token
	}
	id := atoi64(r.PathValue("id"))
	if err := s.Store.RevokeToken(r.Context(), id, owner); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "belirteç bulunamadı"})
		return
	}
	s.audit(r, &p, "belirtec.iptal", r.PathValue("id"), "")
	writeJSON(w, http.StatusOK, map[string]any{})
}

// ---------------------------------------------------------------- ingest keys

var projectRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func (s *Service) keyList(w http.ResponseWriter, r *http.Request) {
	all, err := s.Store.IngestKeys(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	list := []store.IngestKey{}
	for _, k := range all {
		if s.ProjectLevel(r, k.Project) >= LevelAdmin {
			list = append(list, k)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": list})
}

// projectAdminOnly answers for a caller without admin power over project, the way the API
// answers for a project the caller may not see (404) or may not change (403).
func (s *Service) projectAdminOnly(w http.ResponseWriter, r *http.Request, project string) bool {
	switch l := s.ProjectLevel(r, project); {
	case l >= LevelAdmin:
		return true
	case l == 0:
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bu proje yok ya da görme yetkin yok", "code": "project_not_found"})
	default:
		writeJSON(w, http.StatusForbidden, map[string]string{"hata": "bu işlem için yetkin yok", "code": "forbidden"})
	}
	return false
}

func (s *Service) keyCreate(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in struct{ Kind, Project, Env, Name string }
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	prefix := map[string]string{"public": PrefixPublic, "secret": PrefixSecret}[in.Kind]
	if prefix == "" {
		bad(w, `tür "public" ya da "secret" olmalı`)
		return
	}
	in.Project = strings.ToLower(strings.TrimSpace(in.Project))
	if !projectRe.MatchString(in.Project) {
		bad(w, "proje adı küçük harf, rakam, nokta, tire ya da alt çizgi olmalı (en çok 64)")
		return
	}
	if !s.projectAdminOnly(w, r, in.Project) {
		return
	}
	in.Env = strings.TrimSpace(in.Env)
	if in.Env == "" {
		in.Env = s.DefaultEnv
	}
	plain, hash, display := NewSecret(prefix)
	k, err := s.Store.CreateIngestKey(r.Context(), hash, display, in.Kind, in.Project, in.Env, strings.TrimSpace(in.Name))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.audit(r, &p, "anahtar.uretildi", k.Project+"/"+k.Kind, k.Name)
	writeJSON(w, http.StatusOK, map[string]any{"key": k, "secret": plain})
}

func (s *Service) keyRevoke(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in struct {
		GraceHours *int `json:"grace_hours"`
	}
	_ = decode(r, &in)
	grace := 24 * time.Hour
	if in.GraceHours != nil {
		if *in.GraceHours < 0 || *in.GraceHours > 24*30 {
			bad(w, "bekleme süresi 0-720 saat olmalı")
			return
		}
		grace = time.Duration(*in.GraceHours) * time.Hour
	}
	id := atoi64(r.PathValue("id"))
	if s.ProjectRole != nil {
		keys, err := s.Store.IngestKeys(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
			return
		}
		i := slices.IndexFunc(keys, func(k store.IngestKey) bool { return k.ID == id })
		if i < 0 || s.ProjectLevel(r, keys[i].Project) < LevelAdmin {
			writeJSON(w, http.StatusNotFound, map[string]string{"hata": "anahtar bulunamadı ya da zaten iptal"})
			return
		}
	}
	k, err := s.Store.RevokeIngestKey(r.Context(), id, grace)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "anahtar bulunamadı ya da zaten iptal"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.forgetKeys()
	s.audit(r, &p, "anahtar.iptal", k.Project+"/"+k.Kind+" "+k.Prefix, grace.String())
	writeJSON(w, http.StatusOK, map[string]any{"key": k})
}

// ---------------------------------------------------------------- users and audit

func (s *Service) userList(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Users(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": list})
}

func (s *Service) userCreate(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	var in struct{ Email, Name, Role, Password string }
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	if !validEmail(in.Email) {
		bad(w, "geçerli bir e-posta gir")
		return
	}
	if !ValidRole(in.Role) {
		bad(w, `rol "admin", "developer" ya da "viewer" olmalı`)
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		bad(w, err.Error())
		return
	}
	u, err := s.Store.CreateUser(r.Context(), in.Email, strings.TrimSpace(in.Name), hash, in.Role)
	if errors.Is(err, store.ErrExists) {
		writeJSON(w, http.StatusConflict, map[string]string{"hata": "bu e-postayla bir hesap var"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.audit(r, &p, "kullanici.eklendi", u.Email, u.Role)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Service) auditList(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.AuditLog(r.Context(), int(atoi64(r.URL.Query().Get("limit"))))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	if list == nil {
		list = []store.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": list})
}

// userUpdate changes a person's role or turns their access off (offboarding). An admin cannot
// change themselves this way, and the last active admin cannot be removed.
func (s *Service) userUpdate(w http.ResponseWriter, r *http.Request) {
	p, _ := From(r.Context())
	id := atoi64(r.PathValue("id"))
	if id == p.User.ID {
		writeJSON(w, http.StatusConflict, map[string]string{"hata": "kendi rolünü ya da erişimini buradan değiştiremezsin"})
		return
	}
	var in struct {
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
	}
	if err := decode(r, &in); err != nil {
		bad(w, "gövde okunamadı")
		return
	}
	u, err := s.Store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "kişi bulunamadı"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	role, disabled := u.Role, u.Disabled
	if in.Role != nil {
		if !ValidRole(*in.Role) {
			bad(w, `rol "admin", "developer" ya da "viewer" olmalı`)
			return
		}
		role = *in.Role
	}
	if in.Disabled != nil {
		disabled = *in.Disabled
	}
	if u.Role == RoleAdmin && !u.Disabled && (role != RoleAdmin || disabled) {
		users, _ := s.Store.Users(r.Context())
		active := 0
		for _, x := range users {
			if x.Role == RoleAdmin && !x.Disabled {
				active++
			}
		}
		if active <= 1 {
			writeJSON(w, http.StatusConflict, map[string]string{"hata": "son etkin yönetici kaldırılamaz"})
			return
		}
	}
	if err := s.Store.UpdateUser(r.Context(), id, role, disabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"hata": err.Error()})
		return
	}
	s.audit(r, &p, "kullanici.guncellendi", u.Email, fmt.Sprintf("rol=%s devre_disi=%v", role, disabled))
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "role": role, "disabled": disabled})
}
