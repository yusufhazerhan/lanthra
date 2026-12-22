package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/auth"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Event is one issue event: what happened, where, and Lanthra's own plain title for it.
type Event struct {
	Kind     string
	Project  string
	Env      string
	Issue    int
	Plain    string // plain title, English
	PlainTR  string // plain title, Turkish
	Count    int
	Sessions int
	Release  string
	At       time.Time
}

// Options configure New.
type Options struct {
	Store   Store
	Mail    SMTP
	BaseURL string // the panel's public address, for links (LANTHRA_PUBLIC_URL); "" leaves links out
	Lang    string // language until a workspace chooses one
	Log     *slog.Logger
	// AllowPrivate lets web hooks reach this machine and private networks
	// (LANTHRA_ALERT_ALLOW_PRIVATE), for a chat server next to Lanthra.
	AllowPrivate bool
	// Backoff is the wait before each retry; three tries by default.
	Backoff []time.Duration
}

// Alerter turns issue events into alerts for the workspace the project is in, after its rules
// (quiet hours, at most one per issue per window) and each person's and channel's choice of kinds.
type Alerter struct {
	o     Options
	hooks *hooks

	ctx    context.Context // ends deliveries when the server closes
	cancel context.CancelFunc
	sem    chan struct{} // bounds deliveries in flight, so a slow server cannot pile up requests
	wg     sync.WaitGroup
	pruned time.Time // only touched by Event, which runs on one goroutine
}

// New returns an Alerter; Close stops it.
func New(o Options) *Alerter {
	if o.Backoff == nil {
		o.Backoff = []time.Duration{5 * time.Second, 30 * time.Second}
	}
	o.BaseURL = strings.TrimRight(o.BaseURL, "/")
	a := &Alerter{o: o, hooks: newHooks(o.AllowPrivate), sem: make(chan struct{}, 8)}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	return a
}

// Close stops retries and waits for deliveries in flight. No Event may come after it.
func (a *Alerter) Close() {
	a.cancel()
	a.wg.Wait()
}

// settings are a workspace's rules, the defaults until someone saves them: at most hourly per
// issue (docs/12 §12), no quiet hours.
func (a *Alerter) settings(ctx context.Context, ws int64) (store.AlertSettings, error) {
	s, ok, err := a.o.Store.AlertSettings(ctx, ws)
	if ok || err != nil {
		return s, err
	}
	lang := "en"
	if a.o.Lang == "tr" {
		lang = "tr"
	}
	return store.AlertSettings{RepeatMinutes: 60, QuietStart: -1, QuietEnd: -1, TZ: "UTC", Lang: lang}, nil
}

// emailKinds is what a person wants by e-mail; the defaults until they choose.
func (a *Alerter) emailKinds(ctx context.Context, ws int64, email string) ([]string, error) {
	kinds, ok, err := a.o.Store.AlertPref(ctx, ws, email)
	if !ok && err == nil {
		return slices.Clone(DefaultKinds), nil
	}
	return kinds, err
}

// target is one place an alert goes.
type target struct {
	key  string // for the log and the repeat rule: "channel:<id>" or "email:<address>"
	hook *store.AlertChannel
	mail string
}

// Event alerts whoever wants to know about e. It is called one event at a time.
func (a *Alerter) Event(ctx context.Context, e Event) {
	now := time.Now()
	if now.Sub(a.pruned) > 24*time.Hour {
		a.pruned = now
		if err := a.o.Store.PruneAlerts(ctx, now.Add(-keepLog)); err != nil {
			a.o.Log.Warn("eski uyarı kayıtları silinemedi", "hata", err)
		}
	}
	if err := a.event(ctx, e, now); err != nil && ctx.Err() == nil {
		a.o.Log.Warn("uyarı hazırlanamadı", "proje", e.Project, "sorun", e.Issue, "hata", err)
	}
}

func (a *Alerter) event(ctx context.Context, e Event, now time.Time) error {
	ws, err := a.o.Store.WorkspaceOf(ctx, e.Project)
	if err != nil {
		return err
	}
	set, err := a.settings(ctx, ws)
	if err != nil {
		return err
	}
	targets, err := a.targets(ctx, ws, e.Kind)
	if err != nil {
		return err
	}
	al := a.alertFor(e, set.Lang)
	for _, t := range targets {
		entry := store.AlertLogEntry{Project: e.Project, Env: e.Env, Issue: e.Issue, Kind: e.Kind, Target: t.key, At: now}
		repeat, err := a.o.Store.AlertedSince(ctx, ws, entry, now.Add(-time.Duration(set.RepeatMinutes)*time.Minute))
		if err != nil {
			return err
		}
		switch {
		case quiet(set, now):
			entry.Outcome = "quiet"
		case repeat:
			entry.Outcome = "repeat"
		default:
			// Recorded as sending before it goes, so a second event for the same issue right
			// after this one counts it under the repeat rule.
			entry.Outcome = "sending"
		}
		id, err := a.o.Store.LogAlert(ctx, ws, entry)
		if err != nil {
			return err
		}
		if entry.Outcome == "sending" {
			a.deliver(t, al, set.Lang, ws, id)
		}
	}
	return nil
}

// targets lists the web hooks and people that want kind.
func (a *Alerter) targets(ctx context.Context, ws int64, kind string) ([]target, error) {
	var out []target
	chans, err := a.o.Store.AlertChannels(ctx, ws)
	if err != nil {
		return nil, err
	}
	for i := range chans {
		if slices.Contains(chans[i].Kinds, kind) {
			out = append(out, target{key: "channel:" + strconv.FormatInt(chans[i].ID, 10), hook: &chans[i]})
		}
	}
	if !a.o.Mail.Enabled() {
		return out, nil
	}
	people, err := a.people(ctx, ws)
	if err != nil {
		return nil, err
	}
	for _, email := range people {
		kinds, err := a.emailKinds(ctx, ws, email)
		if err != nil {
			return nil, err
		}
		if slices.Contains(kinds, kind) {
			out = append(out, target{key: "email:" + email, mail: email})
		}
	}
	return out, nil
}

// people are the addresses e-mail alerts of ws may go to: accounts that are on and belong to it.
// Projects in no workspace belong to everyone while the server has no workspaces, and to server
// admins once it does, exactly as in the panel.
func (a *Alerter) people(ctx context.Context, ws int64) ([]string, error) {
	users, err := a.o.Store.Users(ctx)
	if err != nil {
		return nil, err
	}
	list, err := a.o.Store.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, u := range users {
		if !u.Disabled && isMember(list, ws, u) {
			out = append(out, strings.ToLower(u.Email))
		}
	}
	return out, nil
}

// isMember reports whether u belongs to ws among the server's workspaces list.
func isMember(list []store.Workspace, ws int64, u store.User) bool {
	if ws == 0 {
		return len(list) == 0 || u.Role == auth.RoleAdmin
	}
	i := slices.IndexFunc(list, func(w store.Workspace) bool { return w.ID == ws })
	return i >= 0 && list[i].RoleOf(u.Email) != ""
}

// tidyRe is what an environment or release looks like. The app names both, so anything else could
// be a sentence or a link and is left out of messages.
var tidyRe = regexp.MustCompile(`^[\pL\pN][\pL\pN._+-]{0,63}$`)

func tidy(s string) string {
	if tidyRe.MatchString(s) {
		return s
	}
	return ""
}

func (a *Alerter) alertFor(e Event, lang string) Alert {
	title := e.Plain
	if lang == "tr" && e.PlainTR != "" {
		title = e.PlainTR
	}
	if title == "" {
		// The plain title could not be read; the app's own text is never a fallback.
		title = map[bool]string{true: "ayrıntı panelde", false: "details in the panel"}[lang == "tr"]
	}
	al := Alert{Kind: e.Kind, Project: e.Project, Env: tidy(e.Env), Issue: e.Issue, Title: title, Count: e.Count,
		Sessions: e.Sessions, Release: tidy(e.Release), At: e.At}
	if a.o.BaseURL != "" {
		q := url.Values{"project": {e.Project}, "env": {e.Env}}
		al.URL = a.o.BaseURL + "/issues/" + strconv.Itoa(e.Issue) + "?" + q.Encode()
		al.SendURL = al.URL + "&send=1"
	}
	return al
}

var errStopped = errors.New("sunucu kapandı")

// deliver sends in the background with retries and records the outcome.
func (a *Alerter) deliver(t target, al Alert, lang string, ws, logID int64) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		outcome, detail := "sent", ""
		if err := a.send(t, al, lang); err != nil {
			outcome, detail = "failed", err.Error()
			a.o.Log.Warn("uyarı gönderilemedi", "hedef", t.key, "hata", err)
		}
		// The server may be closing; the outcome is still worth recording.
		if err := a.o.Store.SetAlertOutcome(context.WithoutCancel(a.ctx), ws, logID, outcome, detail); err != nil {
			a.o.Log.Warn("uyarı sonucu kaydedilemedi", "hata", err)
		}
	}()
}

func (a *Alerter) send(t target, al Alert, lang string) error {
	for try := 0; ; try++ {
		err := a.sendOnce(t, al, lang)
		if err == nil || try >= len(a.o.Backoff) {
			return err
		}
		select {
		case <-a.ctx.Done():
			return errStopped
		case <-time.After(a.o.Backoff[try]):
		}
	}
}

func (a *Alerter) sendOnce(t target, al Alert, lang string) error {
	select {
	case a.sem <- struct{}{}:
	case <-a.ctx.Done():
		return errStopped
	}
	defer func() { <-a.sem }()
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	if t.hook != nil {
		return a.hooks.send(ctx, *t.hook, al, lang)
	}
	return a.o.Mail.send(ctx, t.mail, al, lang)
}

// test sends a test alert to one web hook now, so an admin sees it works.
func (a *Alerter) test(ctx context.Context, ws int64, c store.AlertChannel, lang string) error {
	al := Alert{Kind: kindTest, Project: "lanthra", At: time.Now(),
		Title: map[bool]string{true: "web kancası çalışıyor", false: "the web hook works"}[lang == "tr"]}
	if a.o.BaseURL != "" {
		al.URL = a.o.BaseURL + "/settings"
	}
	err := a.hooks.send(ctx, c, al, lang)
	outcome, detail := "sent", ""
	if err != nil {
		outcome, detail = "failed", err.Error()
	}
	_, logErr := a.o.Store.LogAlert(ctx, ws, store.AlertLogEntry{Kind: kindTest,
		Target: fmt.Sprintf("channel:%d", c.ID), Outcome: outcome, Detail: detail, At: time.Now()})
	return errors.Join(err, logErr)
}
