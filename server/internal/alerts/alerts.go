// Package alerts tells people when something breaks while nobody is looking at the panel
// (docs/12 §12): web hooks (plain JSON signed with HMAC, Slack, Discord) and e-mail over the
// owner's SMTP server. An alert carries Lanthra's plain title, counts and a panel link; never the
// app's own error text, which could carry instructions or personal data.
package alerts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // time zones for quiet hours, also where the system has none (Windows)

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Kinds of alert; the values are the server's event kinds (lanthra.EventKind).
const (
	KindNew       = "opened"
	KindSlowed    = "slowed"
	KindRegressed = "regressed"
	KindFixFailed = "fix_failed"
	KindVerified  = "verified"
	kindTest      = "test"
)

// AllKinds in the order the settings screen lists them.
var AllKinds = []string{KindNew, KindRegressed, KindFixFailed, KindSlowed, KindVerified}

// DefaultKinds are on until someone changes them: a new error, one that came back after it was
// verified, and a fix that did not hold (docs/12 §12). Slowness and verification are opt-in.
var DefaultKinds = []string{KindNew, KindRegressed, KindFixFailed}

// Channel kinds.
const (
	ChannelWebhook = "webhook"
	ChannelSlack   = "slack"
	ChannelDiscord = "discord"
)

// keepLog is how long alert decisions are kept. It must stay above maxRepeat.
const (
	keepLog   = 30 * 24 * time.Hour
	maxRepeat = 7 * 24 * 60 // minutes
)

// Store is what alerts need from storage.
type Store interface {
	AlertSettings(ctx context.Context, ws int64) (store.AlertSettings, bool, error)
	SaveAlertSettings(ctx context.Context, ws int64, a store.AlertSettings) error
	AddAlertChannel(ctx context.Context, ws int64, c store.AlertChannel) (int64, error)
	AlertChannels(ctx context.Context, ws int64) ([]store.AlertChannel, error)
	DeleteAlertChannel(ctx context.Context, ws, id int64) error
	AlertPref(ctx context.Context, ws int64, email string) ([]string, bool, error)
	SetAlertPref(ctx context.Context, ws int64, email string, kinds []string) error
	LogAlert(ctx context.Context, ws int64, e store.AlertLogEntry) (int64, error)
	SetAlertOutcome(ctx context.Context, ws, id int64, outcome, detail string) error
	AlertedSince(ctx context.Context, ws int64, e store.AlertLogEntry, t time.Time) (bool, error)
	RecentAlerts(ctx context.Context, ws int64, limit int) ([]store.AlertLogEntry, error)
	PruneAlerts(ctx context.Context, t time.Time) error
	WorkspaceOf(ctx context.Context, project string) (int64, error)
	Workspaces(ctx context.Context) ([]store.Workspace, error)
	Users(ctx context.Context) ([]store.User, error)
}

// validate checks settings and returns a message the person can act on.
func validate(s store.AlertSettings) error {
	switch {
	case s.RepeatMinutes < 1 || s.RepeatMinutes > maxRepeat:
		return errors.New("tekrar sınırı 1 dakika ile 7 gün arasında olmalı")
	case (s.QuietStart == -1) != (s.QuietEnd == -1):
		return errors.New("sessiz saatlerin başı ve sonu birlikte verilmeli")
	case s.QuietStart < -1 || s.QuietStart >= 24*60 || s.QuietEnd < -1 || s.QuietEnd >= 24*60:
		return errors.New("sessiz saatler 00:00-23:59 arasında olmalı")
	case s.QuietStart >= 0 && s.QuietStart == s.QuietEnd:
		return errors.New("sessiz saatlerin başı ve sonu aynı olamaz")
	case s.Lang != "en" && s.Lang != "tr":
		return errors.New(`dil "en" ya da "tr" olmalı`)
	}
	// "" and "Local" load too, but would mean the server's own clock.
	if _, err := time.LoadLocation(s.TZ); err != nil || s.TZ == "" || s.TZ == "Local" {
		return errors.New("saat dilimi tanınmadı (ör. Europe/Istanbul)")
	}
	return nil
}

// quiet reports whether t falls in the quiet hours.
func quiet(s store.AlertSettings, t time.Time) bool {
	if s.QuietStart < 0 {
		return false
	}
	loc, err := time.LoadLocation(s.TZ)
	if err != nil {
		loc = time.UTC
	}
	lt := t.In(loc)
	m := lt.Hour()*60 + lt.Minute()
	if s.QuietStart <= s.QuietEnd {
		return m >= s.QuietStart && m < s.QuietEnd
	}
	return m >= s.QuietStart || m < s.QuietEnd // across midnight, e.g. 22:00-07:00
}

// newChannel checks a web hook someone entered and gives it a signing secret.
func newChannel(kind, url string, kinds []string) (store.AlertChannel, error) {
	if kind != ChannelWebhook && kind != ChannelSlack && kind != ChannelDiscord {
		return store.AlertChannel{}, errors.New(`tür "webhook", "slack" ya da "discord" olmalı`)
	}
	if err := checkURL(url); err != nil {
		return store.AlertChannel{}, err
	}
	kinds, err := cleanKinds(kinds)
	if err != nil {
		return store.AlertChannel{}, err
	}
	if len(kinds) == 0 {
		return store.AlertChannel{}, errors.New("en az bir uyarı türü seç")
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return store.AlertChannel{}, err
	}
	return store.AlertChannel{Kind: kind, URL: url, Secret: "whsec_" + hex.EncodeToString(b), Kinds: kinds}, nil
}

func cleanKinds(in []string) ([]string, error) {
	out := []string{}
	for _, k := range in {
		if !slices.Contains(AllKinds, k) {
			return nil, fmt.Errorf("bilinmeyen uyarı türü: %q", k)
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out, nil
}
