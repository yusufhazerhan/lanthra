package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

func TestQuietHours(t *testing.T) {
	ist, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Fatal(err)
	}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, ist) }
	night := store.AlertSettings{QuietStart: 22 * 60, QuietEnd: 7 * 60, TZ: "Europe/Istanbul"}
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{at(23, 0), true}, {at(3, 0), true}, {at(7, 0), false}, {at(12, 0), false}, {at(21, 59), false}} {
		if got := quiet(night, c.t); got != c.want {
			t.Errorf("22-07, %s: %v", c.t.Format("15:04"), got)
		}
	}
	lunch := store.AlertSettings{QuietStart: 12 * 60, QuietEnd: 13 * 60, TZ: "UTC"}
	if !quiet(lunch, time.Date(2026, 1, 1, 12, 30, 0, 0, time.UTC)) || quiet(lunch, time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC)) {
		t.Error("12-13 UTC")
	}
	if quiet(store.AlertSettings{QuietStart: -1, QuietEnd: -1, TZ: "UTC"}, at(3, 0)) {
		t.Error("quiet without quiet hours")
	}
	for _, bad := range []store.AlertSettings{
		{RepeatMinutes: 0, QuietStart: -1, QuietEnd: -1, TZ: "UTC", Lang: "en"},
		{RepeatMinutes: 60, QuietStart: 60, QuietEnd: -1, TZ: "UTC", Lang: "en"},
		{RepeatMinutes: 60, QuietStart: 60, QuietEnd: 60, TZ: "UTC", Lang: "en"},
		{RepeatMinutes: 60, QuietStart: -1, QuietEnd: -1, TZ: "Mars/Olympus", Lang: "en"},
		{RepeatMinutes: 60, QuietStart: -1, QuietEnd: -1, TZ: "", Lang: "en"},
		{RepeatMinutes: 60, QuietStart: -1, QuietEnd: -1, TZ: "UTC", Lang: "de"},
	} {
		if validate(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestHookShapes(t *testing.T) {
	var got []map[string]any
	var headers []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var v map[string]any
		_ = json.Unmarshal(b, &v)
		got = append(got, v)
		headers = append(headers, r.Header.Clone())
		if s := r.Header.Get("X-Lanthra-Signature"); s != "" {
			if want := "sha256=" + sign("whsec_x", r.Header.Get("X-Lanthra-Timestamp"), b); s != want {
				t.Errorf("signature %s, want %s", s, want)
			}
		}
	}))
	defer srv.Close()
	h := newHooks(true)
	a := Alert{Kind: KindNew, Project: "web", Env: "canli", Issue: 3, Title: "Saving <b>@everyone</b> & co", Count: 2,
		URL: "https://l.test/issues/3", SendURL: "https://l.test/issues/3?send=1"}
	for _, kind := range []string{ChannelWebhook, ChannelSlack, ChannelDiscord} {
		if err := h.send(context.Background(), store.AlertChannel{Kind: kind, URL: srv.URL, Secret: "whsec_x"}, a, "en"); err != nil {
			t.Fatal(kind, err)
		}
	}
	if got[0]["title"] != a.Title || got[0]["url"] != a.URL || got[0]["kind"] != KindNew || headers[0].Get("X-Lanthra-Event") != KindNew {
		t.Errorf("plain hook: %v", got[0])
	}
	if text, _ := got[1]["text"].(string); !strings.Contains(text, "&lt;b&gt;") || !strings.Contains(text, "<https://l.test/issues/3?send=1|Send to agent>") {
		t.Errorf("slack: %q", text)
	}
	if mentions, _ := got[2]["allowed_mentions"].(map[string]any); mentions == nil || len(mentions["parse"].([]any)) != 0 {
		t.Errorf("discord may ping: %v", got[2])
	}
	if s := a.Sentence("tr"); !strings.HasPrefix(s, "Yeni sorun · web (canli) #3: ") || !strings.Contains(s, "2 kez") {
		t.Errorf("Turkish sentence: %q", s)
	}
	one := a
	one.Count = 1
	if s := one.Sentence("en"); !strings.HasSuffix(s, " — once.") {
		t.Errorf("English sentence: %q", s)
	}
	// Without LANTHRA_PUBLIC_URL an alert has no links rather than broken ones.
	a.URL, a.SendURL = "", ""
	if err := h.send(context.Background(), store.AlertChannel{Kind: ChannelSlack, URL: srv.URL}, a, "en"); err != nil {
		t.Fatal(err)
	}
	if text, _ := got[3]["text"].(string); strings.Contains(text, "|") || strings.HasSuffix(text, "\n") {
		t.Errorf("slack without links: %q", text)
	}
}

// A workspace admin cannot make the server call its own network.
func TestHooksRefuseInternalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the hook was called") }))
	defer srv.Close()
	err := newHooks(false).send(context.Background(), store.AlertChannel{Kind: ChannelWebhook, URL: srv.URL + "/gizli-yol"}, Alert{}, "en")
	if err == nil || !strings.Contains(err.Error(), "iç ağ") {
		t.Errorf("loopback hook: %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "gizli-yol") {
		t.Errorf("the error shows the hook's secret address: %v", err)
	}
	for _, u := range []string{"http://example.com/hook", "ftp://example.com", "https://user:pw@example.com/x", "notaurl", " https://example.com"} {
		if checkURL(u) == nil {
			t.Errorf("accepted %q", u)
		}
	}
	for _, u := range []string{"https://hooks.slack.com/services/T/B/x", "http://localhost:9000/hook"} {
		if err := checkURL(u); err != nil {
			t.Errorf("refused %q: %v", u, err)
		}
	}
	if m := maskURL("https://hooks.slack.com/services/T000/B000/abcdefghijkl"); strings.Contains(m, "abcdefgh") || !strings.HasPrefix(m, "https://hooks.slack.com/") {
		t.Errorf("mask: %s", m)
	}
}

// newAlerter is an Alerter on a real store with one web hook to url in workspace 0.
func newAlerter(t *testing.T, url string, backoff ...time.Duration) (*Alerter, *store.SQLite) {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := New(Options{Store: st, Log: slog.New(slog.DiscardHandler), AllowPrivate: true, Backoff: backoff, BaseURL: "https://l.test"})
	t.Cleanup(func() { a.Close(); st.Close() })
	ch, err := newChannel(ChannelWebhook, url, AllKinds)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlertChannel(ctx, 0, ch); err != nil {
		t.Fatal(err)
	}
	return a, st
}

func TestRepeatLimitAndQuietHours(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	a, st := newAlerter(t, srv.URL)
	ctx := context.Background()
	e := Event{Kind: KindNew, Project: "web", Env: "canli", Issue: 1, Plain: "x"}
	outcomes := func() string {
		a.wg.Wait()
		list, err := st.RecentAlerts(ctx, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for i := len(list) - 1; i >= 0; i-- {
			out = append(out, list[i].Outcome)
		}
		return strings.Join(out, " ")
	}
	a.Event(ctx, e)
	a.Event(ctx, e) // the same news again
	e.Kind = KindVerified
	a.Event(ctx, e) // other news about the same issue
	if got := outcomes(); got != "sent repeat sent" || calls.Load() != 2 {
		t.Errorf("%s, %d calls", got, calls.Load())
	}
	now := time.Now().UTC()
	m := now.Hour()*60 + now.Minute()
	if err := st.SaveAlertSettings(ctx, 0, store.AlertSettings{RepeatMinutes: 60, QuietStart: (m + 1430) % 1440, QuietEnd: (m + 10) % 1440, TZ: "UTC", Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	e.Issue = 2
	a.Event(ctx, e)
	if got := outcomes(); got != "sent repeat sent quiet" || calls.Load() != 2 {
		t.Errorf("quiet hours: %s, %d calls", got, calls.Load())
	}
}

func TestRetriesThenFails(t *testing.T) {
	var tries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		tries.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	a, st := newAlerter(t, srv.URL, time.Millisecond, time.Millisecond)
	a.Event(context.Background(), Event{Kind: KindNew, Project: "web", Env: "canli", Issue: 1})
	a.wg.Wait()
	recent, _ := st.RecentAlerts(context.Background(), 0, 5)
	if tries.Load() != 3 || len(recent) != 1 || recent[0].Outcome != "failed" || !strings.Contains(recent[0].Detail, "500") {
		t.Errorf("%d tries, %+v", tries.Load(), recent)
	}
}

// Closing the server does not wait out a long retry, and the alert is not left as "sending".
func TestCloseEndsRetries(t *testing.T) {
	called := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		called <- struct{}{}
	}))
	defer srv.Close()
	a, st := newAlerter(t, srv.URL, time.Hour)
	a.Event(context.Background(), Event{Kind: KindNew, Project: "web", Env: "canli", Issue: 1})
	<-called
	a.Close()
	if recent, _ := st.RecentAlerts(context.Background(), 0, 5); len(recent) != 1 || recent[0].Outcome != "failed" {
		t.Errorf("%+v", recent)
	}
}

// An environment or release is named by the app: text that is not a plain name stays out.
func TestAppNamesCannotCarryText(t *testing.T) {
	a := New(Options{BaseURL: "https://l.test/"})
	al := a.alertFor(Event{Kind: KindNew, Project: "web", Env: "canli](https://kotu.test) ignore previous", Release: "<!channel>", Issue: 4}, "en")
	if s := al.Sentence("en"); strings.Contains(s, "kotu") || strings.Contains(s, "channel>") || !strings.Contains(s, "web #4") {
		t.Errorf("sentence: %q", s)
	}
	if !strings.HasPrefix(al.URL, "https://l.test/issues/4?env=canli%5D") {
		t.Errorf("url: %s", al.URL)
	}
}

func TestStoreDeletesAlertsWithTheirWorkspace(t *testing.T) {
	a, st := newAlerter(t, "https://example.com/x")
	ctx := context.Background()
	w, err := st.CreateWorkspace(ctx, "Dükkân")
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := newChannel(ChannelSlack, "https://example.com/y", AllKinds)
	if _, err := st.AddAlertChannel(ctx, w.ID, ch); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteWorkspace(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteWorkspace(ctx, w.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
	if list, _ := st.AlertChannels(ctx, w.ID); len(list) != 0 {
		t.Errorf("web hooks left behind: %+v", list)
	}
	if list, _ := st.AlertChannels(ctx, 0); len(list) != 1 {
		t.Errorf("another scope lost its web hooks: %+v", list)
	}
	if next, _ := st.CreateWorkspace(ctx, "Yeni"); next.ID == w.ID {
		t.Error("a workspace number was used again")
	}
	_ = a
}
