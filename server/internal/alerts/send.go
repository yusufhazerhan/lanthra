package alerts

// Sending: the alert text, web hooks in three shapes and e-mail. Alerts go only to addresses a
// workspace or server admin entered and to the owner's own mail server (docs/12 §12).

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Alert is what one message says.
type Alert struct {
	Kind     string    `json:"kind"`
	Project  string    `json:"project"`
	Env      string    `json:"env,omitempty"`
	Issue    int       `json:"issue"`
	Title    string    `json:"title"` // Lanthra's plain title, in the workspace's language
	Count    int       `json:"count"`
	Sessions int       `json:"sessions_24h"`
	Release  string    `json:"release,omitempty"`
	URL      string    `json:"url,omitempty"`      // the issue in the panel
	SendURL  string    `json:"send_url,omitempty"` // the same page, opening "send to agent"
	At       time.Time `json:"at"`
}

var headline = map[string]map[string]string{
	"en": {KindNew: "New issue", KindSlowed: "Slowness", KindRegressed: "Came back", KindFixFailed: "Fix did not hold", KindVerified: "Verified", kindTest: "Test alert"},
	"tr": {KindNew: "Yeni sorun", KindSlowed: "Yavaşlama", KindRegressed: "Tekrarladı", KindFixFailed: "Düzeltme tutmadı", KindVerified: "Doğrulandı", kindTest: "Deneme uyarısı"},
}

// Sentence is the alert in one plain sentence.
func (a Alert) Sentence(lang string) string {
	if lang != "tr" {
		lang = "en"
	}
	h := headline[lang][a.Kind]
	if lang == "tr" {
		s := h + " · " + a.where() + ": " + a.Title
		if a.Count > 0 {
			s += fmt.Sprintf(" — %d kez", a.Count)
		}
		if a.Release != "" {
			s += ", sürüm " + short(a.Release)
		}
		return s + "."
	}
	s := h + " · " + a.where() + ": " + a.Title
	switch {
	case a.Count == 1:
		s += " — once"
	case a.Count > 1:
		s += fmt.Sprintf(" — %d times", a.Count)
	}
	if a.Release != "" {
		s += ", release " + short(a.Release)
	}
	return s + "."
}

// where is the project, environment and issue number, as far as the alert has them.
func (a Alert) where() string {
	s := a.Project
	if a.Env != "" {
		s += " (" + a.Env + ")"
	}
	if a.Issue > 0 {
		s += " #" + strconv.Itoa(a.Issue)
	}
	return s
}

func short(release string) string {
	if len(release) > 12 {
		return release[:12]
	}
	return release
}

// link is a panel page an alert points at.
type link struct{ label, url string }

// links are the alert's panel pages; none when the server does not know its public address.
func (a Alert) links(lang string) []link {
	open, send := "Open in Lanthra", "Send to agent"
	if lang == "tr" {
		open, send = "Panelde aç", "Ajana gönder"
	}
	var out []link
	if a.URL != "" {
		out = append(out, link{open, a.URL})
	}
	if a.SendURL != "" {
		out = append(out, link{send, a.SendURL})
	}
	return out
}

// ---------------------------------------------------------------- web hooks

// hooks posts alerts to web hooks. Its client refuses private, loopback and link-local addresses
// unless allowPrivate is set: a workspace admin must not be able to make the server call services
// inside its own network.
type hooks struct{ client *http.Client }

func newHooks(allowPrivate bool) *hooks {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return err
		}
		if blocked(ip) {
			return fmt.Errorf("iç ağ adresine uyarı gönderilmez: %s", ip)
		}
		return nil
	}}
	return &hooks{client: &http.Client{
		Timeout: 15 * time.Second,
		// The dialer checks every connection; a proxy would hide the real address from it.
		Transport: &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, Proxy: nil},
		// Web hooks do not need redirects, and one could carry the message somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func blocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip) // carrier-grade NAT, also used by some clouds' internal networks
}

// checkURL accepts https web hook addresses (http only for localhost, for local trials).
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || len(raw) > 2048 || u.User != nil {
		return errors.New("geçerli bir web kancası adresi gir")
	}
	host := u.Hostname()
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1"):
	default:
		return errors.New("web kancası adresi https:// ile başlamalı")
	}
	return nil
}

// maskURL hides the secret part of a hook address (Slack and Discord put the key in the path).
func maskURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "?"
	}
	p := u.Path
	if len(p) > 12 {
		p = p[:8] + "…" + p[len(p)-4:]
	}
	return u.Scheme + "://" + u.Host + p
}

// send posts a to c in c's shape.
func (h *hooks) send(ctx context.Context, c store.AlertChannel, a Alert, lang string) error {
	var body []byte
	headers := map[string]string{"Content-Type": "application/json"}
	switch c.Kind {
	case ChannelSlack:
		esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
		var pages []string
		for _, l := range a.links(lang) {
			pages = append(pages, fmt.Sprintf("<%s|%s>", l.url, l.label))
		}
		text := strings.TrimSpace(esc.Replace(a.Sentence(lang)) + "\n" + strings.Join(pages, " · "))
		body, _ = json.Marshal(map[string]any{"text": text, "unfurl_links": false})
	case ChannelDiscord:
		text := a.Sentence(lang)
		for _, l := range a.links(lang) {
			text += fmt.Sprintf("\n%s: <%s>", l.label, l.url)
		}
		// No mentions: a title must not be able to ping @everyone.
		body, _ = json.Marshal(map[string]any{"content": text, "allowed_mentions": map[string]any{"parse": []string{}}})
	default:
		body, _ = json.Marshal(struct {
			Alert
			Text string `json:"text"`
		}{a, a.Sentence(lang)})
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		headers["X-Lanthra-Event"] = a.Kind
		headers["X-Lanthra-Timestamp"] = ts
		headers["X-Lanthra-Signature"] = "sha256=" + sign(c.Secret, ts, body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", "Lanthra-Alerts/1")
	resp, err := h.client.Do(req)
	if err != nil {
		// The client's error quotes the whole address, whose path is a key at Slack and Discord;
		// this text is logged and shown.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("web kancası %d döndü", resp.StatusCode)
	}
	return nil
}

// sign is the signature of a plain web hook: hex HMAC-SHA256 over "<timestamp>.<body>", so a
// receiver can check both the sender and the age of the message.
func sign(secret, timestamp string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(timestamp + "."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// ---------------------------------------------------------------- e-mail

// SMTP sends e-mail through the owner's mail server.
type SMTP struct {
	Host     string // LANTHRA_SMTP_HOST; empty: no e-mail alerts
	Port     int    // LANTHRA_SMTP_PORT, default 587 (STARTTLS); 465 is implicit TLS
	User     string // LANTHRA_SMTP_USER
	Password string // LANTHRA_SMTP_PASSWORD
	From     string // LANTHRA_SMTP_FROM
}

// Enabled reports whether e-mail alerts can be sent.
func (s SMTP) Enabled() bool { return s.Host != "" && s.From != "" }

// send mails a to one address.
func (s SMTP) send(ctx context.Context, to string, a Alert, lang string) error {
	if strings.ContainsAny(to, "\r\n") {
		return errors.New("geçersiz adres")
	}
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("LANTHRA_SMTP_FROM geçersiz: %w", err)
	}
	subject := a.Sentence(lang)
	text := subject + "\r\n\r\n"
	for _, l := range a.links(lang) {
		text += l.label + ": " + l.url + "\r\n"
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	if len([]rune(subject)) > 150 {
		subject = string([]rune(subject)[:150]) + "…"
	}
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n", from, to,
		mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&msg, "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\nAuto-Submitted: auto-generated\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	for len(enc) > 76 {
		msg.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	msg.WriteString(enc + "\r\n")
	return s.deliver(ctx, from.Address, to, msg.Bytes())
}

func (s SMTP) deliver(ctx context.Context, from, to string, msg []byte) error {
	port := s.Port
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(port))
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if port == 465 {
		conn, err = tls.DialWithDialer(&d, "tcp", addr, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok && port != 465 {
		if err := c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if s.User != "" {
		// PlainAuth refuses to send the password without TLS, except to localhost.
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
