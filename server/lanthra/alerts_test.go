// Alerts end to end: an error in a live app reaches a web hook and an inbox as one plain sentence
// with a panel link and no app text, and only people who may see the project hear of it.
package lanthra

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeSMTP accepts mail without TLS or auth and keeps each message's recipient and decoded body.
type fakeSMTP struct {
	ln   net.Listener
	mu   sync.Mutex
	mail []struct{ To, Body string }
}

func startSMTP(t *testing.T) *fakeSMTP {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	say("220 sahte ESMTP")
	var to string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			say("250 sahte")
		case strings.HasPrefix(cmd, "RCPT"):
			to = strings.Trim(strings.TrimSpace(line)[len("RCPT TO:"):], "<>")
			say("250 ok")
		case cmd == "DATA":
			say("354 go")
			var msg strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				msg.WriteString(l)
			}
			_, body, _ := strings.Cut(msg.String(), "\r\n\r\n")
			dec, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
			f.mu.Lock()
			f.mail = append(f.mail, struct{ To, Body string }{to, string(dec)})
			f.mu.Unlock()
			say("250 queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (f *fakeSMTP) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.mail)
}

// hookSink records what web hooks receive.
type hookSink struct {
	mu  sync.Mutex
	got []map[string]any
	srv *httptest.Server
}

func startHook(t *testing.T) *hookSink {
	h := &hookSink{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &v)
		v["_signature"] = r.Header.Get("X-Lanthra-Signature")
		v["_timestamp"] = r.Header.Get("X-Lanthra-Timestamp")
		v["_raw"] = string(b)
		h.mu.Lock()
		h.got = append(h.got, v)
		h.mu.Unlock()
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *hookSink) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.got)
}

// alertHarness is a server that mails to a fake mail server and may call hooks on this machine.
func alertHarness(t *testing.T) (*harness, *fakeSMTP) {
	mail := startSMTP(t)
	_, port, _ := net.SplitHostPort(mail.ln.Addr().String())
	return newHarness(t, map[string]string{
		"LANTHRA_SMTP_HOST": "127.0.0.1", "LANTHRA_SMTP_PORT": port, "LANTHRA_SMTP_FROM": "Lanthra <uyari@lanthra.test>",
		"LANTHRA_PUBLIC_URL": "https://panel.lanthra.test/", "LANTHRA_ALERT_ALLOW_PRIVATE": "1",
	}), mail
}

// settled waits until no delivery is in flight and returns how many alerts had each outcome.
func settled(c *client, path string) map[string]int {
	c.h.t.Helper()
	var n map[string]int
	waitFor(c.h.t, "outcomes", func() bool {
		var got struct{ Recent []struct{ Outcome string } }
		c.must("GET", path, nil, &got)
		n = map[string]int{}
		for _, e := range got.Recent {
			n[e.Outcome]++
		}
		return n["sending"] == 0
	})
	return n
}

func TestErrorReachesHooksAndInbox(t *testing.T) {
	h, mail := alertHarness(t)
	hook := startHook(t)
	owner := h.owner()
	ws := owner.workspace("Dükkân", "dukkan-web")
	ayse := h.person(owner, "ayse@dukkan.test", "viewer")
	ali := h.person(owner, "ali@dukkan.test", "viewer")
	stranger := h.person(owner, "can@kirtasiye.test", "developer")
	owner.addMember(ws, "ayse@dukkan.test", "admin")
	owner.addMember(ws, "ali@dukkan.test", "viewer")
	path := strings.Replace(ws, "workspaces", "alerts", 1)

	// Only an admin of the workspace changes where alerts go; a stranger does not even see it.
	newHook := map[string]any{"kind": "webhook", "url": hook.srv.URL, "kinds": []string{"opened", "regressed"}}
	ali.want(403, "POST", path+"/channels", newHook)
	stranger.want(404, "GET", path, nil)
	stranger.want(404, "GET", "/api/alerts/0", nil)
	h.agent(ayse.newToken()).want(403, "PUT", path+"/settings", `{"repeat_minutes":60,"quiet_start":-1,"quiet_end":-1,"tz":"UTC","lang":"en"}`)
	h.agent(ayse.newToken()).want(403, "GET", path, nil)
	owner.want(409, "PUT", path+"/me", `{"kinds":["opened"]}`) // not a member: no e-mail to choose

	var added struct {
		Channel struct{ ID int64 }
		Secret  string
	}
	ayse.must("POST", path+"/channels", newHook, &added)
	ayse.must("POST", path+"/channels", map[string]any{"kind": "slack", "url": hook.srv.URL, "kinds": []string{"opened"}}, nil)
	ali.must("PUT", path+"/me", map[string]any{"kinds": []string{}}, nil) // ali turns e-mail off
	ayse.must("POST", path+"/channels/"+strconv.FormatInt(added.Channel.ID, 10)+"/test", nil, nil)
	if hook.count() != 1 {
		t.Fatalf("test alert: %d", hook.count())
	}

	h.sendError(ayse.key("dukkan-web"), "dukkan-web", strings.Repeat("c", 32), "a1b2c3d4e5f6a7b8")
	waitFor(t, "web hook, Slack and e-mail", func() bool { return hook.count() >= 3 && mail.count() >= 1 })
	if n := settled(ayse, path); n["sent"] != 4 { // test, plain hook, Slack, ayşe's e-mail
		t.Errorf("outcomes: %v", n)
	}

	hook.mu.Lock()
	plainHook, slack := hook.got[1], hook.got[2]
	hook.mu.Unlock()
	if plainHook["kind"] == nil {
		plainHook, slack = slack, plainHook
	}
	raw := plainHook["_raw"].(string)
	if plainHook["kind"] != "opened" || plainHook["project"] != "dukkan-web" || plainHook["env"] != "canli" ||
		plainHook["url"] != "https://panel.lanthra.test/issues/1?env=canli&project=dukkan-web" || plainHook["title"] == "" ||
		plainHook["release"] != "a1b2c3d4e5f6a7b8" {
		t.Errorf("plain hook: %s", raw)
	}
	mac := hmac.New(sha256.New, []byte(added.Secret))
	io.WriteString(mac, plainHook["_timestamp"].(string)+"."+raw)
	if want := "sha256=" + hex.EncodeToString(mac.Sum(nil)); plainHook["_signature"] != want {
		t.Errorf("signature %v, want %s", plainHook["_signature"], want)
	}
	if text, _ := slack["text"].(string); !strings.Contains(text, "send=1|Send to agent>") {
		t.Errorf("slack: %v", slack)
	}
	mail.mu.Lock()
	inbox := slices.Clone(mail.mail)
	mail.mu.Unlock()
	if len(inbox) != 1 || inbox[0].To != "ayse@dukkan.test" || !strings.Contains(inbox[0].Body, "https://panel.lanthra.test/issues/1?") {
		t.Fatalf("mail: %+v", inbox)
	}
	// The app's own error text goes nowhere.
	for _, out := range []string{raw, slack["_raw"].(string), inbox[0].Body} {
		if strings.Contains(out, "Cannot read") || strings.Contains(out, "boom") {
			t.Errorf("app text in an alert: %s", out)
		}
	}
	if _, body := owner.do("GET", "/metrics", nil); !strings.Contains(body, `lanthra_alerts_24h{outcome="sent"} 4`) {
		t.Errorf("metrics: %s", body)
	}
	// The hook's address is never shown again.
	if _, body := ayse.do("GET", path, nil); strings.Contains(body, added.Secret) || strings.Contains(body, "email:ali@") {
		t.Errorf("alert settings: %s", body)
	}
}

// Alerts need no workspace: then they go to everyone with an account that is on.
func TestAlertsWithoutWorkspaces(t *testing.T) {
	h, mail := alertHarness(t)
	owner := h.owner()
	ali := h.person(owner, "ali@ornek.test", "viewer")
	h.person(owner, "eski@ornek.test", "developer")
	owner.must("PATCH", "/api/users/3", map[string]any{"disabled": true}, nil)
	ali.want(403, "PUT", "/api/alerts/0/settings", `{}`)
	ali.want(200, "GET", "/api/alerts/0", nil)
	ali.want(404, "GET", "/api/alerts/7", nil)

	h.sendError(owner.key("web"), "web", strings.Repeat("d", 32), "v1")
	waitFor(t, "two e-mails", func() bool { return mail.count() >= 2 })
	settled(owner, "/api/alerts/0")
	mail.mu.Lock()
	defer mail.mu.Unlock()
	to := []string{}
	for _, m := range mail.mail {
		to = append(to, m.To)
	}
	slices.Sort(to)
	if !slices.Equal(to, []string{"ali@ornek.test", "sahip@lanthra.test"}) {
		t.Errorf("mailed %v", to)
	}
}
