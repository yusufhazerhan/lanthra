// Package config loads server settings (F1.2). Order: environment variables, then defaults.
// (A settings file under the data directory comes with the UI's settings screen.)
package config

import (
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config is the server configuration.
type Config struct {
	Bind           string        // LANTHRA_BIND, default 127.0.0.1 (exposing is a deliberate choice)
	Port           int           // LANTHRA_PORT, UI + API + MCP + OTLP/HTTP, default 4400
	OTLPPort       int           // LANTHRA_OTLP_PORT, standard OTLP/HTTP port, default 4318; 0 disables
	DataDir        string        // LANTHRA_DATA_DIR
	Project        string        // LANTHRA_PROJECT, default project for data without lanthra.project
	Env            string        // LANTHRA_ENV, default "yerel"
	Retention      time.Duration // LANTHRA_RETENTION_HOURS, default 72h
	MaxBodyBytes   int64         // LANTHRA_MAX_BODY_MB, default 16
	QueueBatches   int           // LANTHRA_QUEUE_BATCHES, default 1024
	AllowedOrigins []string      // LANTHRA_ALLOWED_ORIGINS, comma separated; empty = local origins
	AllowedHosts   []string      // LANTHRA_ALLOWED_HOSTS: extra host names local mode answers on (containers)
	DebugDumpDir   string        // LANTHRA_DEBUG_DUMP_DIR, development only: save raw OTLP bodies
	Lang           string        // LANTHRA_LANG: prompt language for agents, "en" (default) or "tr"

	// Server mode (F12, docs/12 §2): accounts, sessions, ingest keys. Local mode needs none of it
	// and only listens on the loopback address.
	Mode           string         // LANTHRA_MODE: "local" (default) or "server"
	TrustedProxies []netip.Prefix // LANTHRA_TRUSTED_PROXIES: comma separated IPs or CIDRs
	TLSCert        string         // LANTHRA_TLS_CERT and LANTHRA_TLS_KEY: terminate TLS here
	TLSKey         string

	// Tail sampling (F12.9, docs/12 §6.2). On by default in server mode, off locally.
	Sampling       bool    // LANTHRA_SAMPLING: "on" or "off"
	SampleBaseRate float64 // LANTHRA_SAMPLE_BASE_RATE: share of ordinary traces kept, default 0.05
	SampleFloor    int     // LANTHRA_SAMPLE_FLOOR: traces kept per flow per hour regardless, default 10
	SlowMS         int     // LANTHRA_SLOW_MS: runs at least this slow are always kept, default 3000

	ProjectSpansPerSec int // LANTHRA_PROJECT_SPANS_PER_SEC: ingest quota per project (0: none; server default 2000)
	MaxDiskMB          int // LANTHRA_MAX_DISK_MB: delete the oldest raw data above this size (0: no limit)

	// Alerts (server mode). E-mail needs a mail server; web hooks are entered in the panel.
	PublicURL         string // LANTHRA_PUBLIC_URL: the panel's address, for the links in alerts
	SMTPHost          string // LANTHRA_SMTP_HOST; empty: no e-mail alerts
	SMTPPort          int    // LANTHRA_SMTP_PORT, default 587 (STARTTLS); 465 is TLS from the start
	SMTPUser          string // LANTHRA_SMTP_USER
	SMTPPassword      string // LANTHRA_SMTP_PASSWORD
	SMTPFrom          string // LANTHRA_SMTP_FROM: "alerts@example.com" or "Lanthra <alerts@example.com>"
	AlertAllowPrivate bool   // LANTHRA_ALERT_ALLOW_PRIVATE=1: web hooks may go to private addresses
}

// Server reports whether server mode is on.
func (c Config) Server() bool { return c.Mode == "server" }

// Load reads the environment.
func Load() (Config, error) {
	c := Config{
		Bind:         env("LANTHRA_BIND", "127.0.0.1"),
		Project:      env("LANTHRA_PROJECT", "varsayilan"),
		Env:          env("LANTHRA_ENV", "yerel"),
		DataDir:      os.Getenv("LANTHRA_DATA_DIR"),
		DebugDumpDir: os.Getenv("LANTHRA_DEBUG_DUMP_DIR"),
		Lang:         env("LANTHRA_LANG", "en"),
		Mode:         env("LANTHRA_MODE", "local"),
		TLSCert:      os.Getenv("LANTHRA_TLS_CERT"),
		TLSKey:       os.Getenv("LANTHRA_TLS_KEY"),
		Port:         4400,
		OTLPPort:     4318,
		Retention:    72 * time.Hour,
		MaxBodyBytes: 16 << 20,
		QueueBatches: 1024,
	}
	var err error
	if c.Port, err = intEnv("LANTHRA_PORT", c.Port); err != nil {
		return c, err
	}
	if c.OTLPPort, err = intEnv("LANTHRA_OTLP_PORT", c.OTLPPort); err != nil {
		return c, err
	}
	h, err := intEnv("LANTHRA_RETENTION_HOURS", 72)
	if err != nil {
		return c, err
	}
	c.Retention = time.Duration(h) * time.Hour
	mb, err := intEnv("LANTHRA_MAX_BODY_MB", 16)
	if err != nil {
		return c, err
	}
	c.MaxBodyBytes = int64(mb) << 20
	if c.QueueBatches, err = intEnv("LANTHRA_QUEUE_BATCHES", c.QueueBatches); err != nil {
		return c, err
	}
	for _, o := range strings.Split(os.Getenv("LANTHRA_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	for _, h := range strings.Split(os.Getenv("LANTHRA_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			c.AllowedHosts = append(c.AllowedHosts, h)
		}
	}
	if c.Mode != "local" && c.Mode != "server" {
		return c, fmt.Errorf("LANTHRA_MODE \"local\" ya da \"server\" olmalı, %q geldi", c.Mode)
	}
	for _, v := range strings.Split(os.Getenv("LANTHRA_TRUSTED_PROXIES"), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		if !strings.Contains(v, "/") {
			if a, err := netip.ParseAddr(v); err == nil {
				v = netip.PrefixFrom(a, a.BitLen()).String()
			}
		}
		pfx, err := netip.ParsePrefix(v)
		if err != nil {
			return c, fmt.Errorf("LANTHRA_TRUSTED_PROXIES içinde geçersiz adres %q", v)
		}
		c.TrustedProxies = append(c.TrustedProxies, pfx.Masked())
	}
	if c.Server() && os.Getenv("LANTHRA_ENV") == "" {
		c.Env = "canli" // data without an environment in server mode is production data
	}
	switch v := env("LANTHRA_SAMPLING", ""); v {
	case "":
		c.Sampling = c.Server()
	case "on":
		c.Sampling = true
	case "off":
		c.Sampling = false
	default:
		return c, fmt.Errorf("LANTHRA_SAMPLING \"on\" ya da \"off\" olmalı, %q geldi", v)
	}
	c.SampleBaseRate = 0.05
	if v := os.Getenv("LANTHRA_SAMPLE_BASE_RATE"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 || f > 1 {
			return c, fmt.Errorf("LANTHRA_SAMPLE_BASE_RATE 0 ile 1 arasında olmalı (ör. 0.05), %q geldi", v)
		}
		c.SampleBaseRate = f
	}
	if c.SampleFloor, err = intEnv("LANTHRA_SAMPLE_FLOOR", 10); err != nil {
		return c, err
	}
	if c.SlowMS, err = intEnv("LANTHRA_SLOW_MS", 3000); err != nil {
		return c, err
	}
	quota := 0
	if c.Server() {
		quota = 2000
	}
	if c.ProjectSpansPerSec, err = intEnv("LANTHRA_PROJECT_SPANS_PER_SEC", quota); err != nil {
		return c, err
	}
	if c.MaxDiskMB, err = intEnv("LANTHRA_MAX_DISK_MB", 0); err != nil {
		return c, err
	}
	if err := c.loadAlerts(); err != nil {
		return c, err
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return c, fmt.Errorf("LANTHRA_TLS_CERT ve LANTHRA_TLS_KEY birlikte verilmeli")
	}
	if c.DataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return c, fmt.Errorf("veri klasörü bulunamadı; LANTHRA_DATA_DIR ayarla: %w", err)
		}
		c.DataDir = filepath.Join(home, ".lanthra", "data")
	}
	return c, nil
}

// loadAlerts reads and checks the alert settings, so a mistake shows at start and not when the
// first alert is due.
func (c *Config) loadAlerts() error {
	c.PublicURL = strings.TrimRight(env("LANTHRA_PUBLIC_URL", ""), "/")
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return fmt.Errorf("LANTHRA_PUBLIC_URL panelin tam adresi olmalı (ör. https://lanthra.example.com), %q geldi", c.PublicURL)
		}
	}
	c.SMTPHost, c.SMTPUser, c.SMTPFrom = env("LANTHRA_SMTP_HOST", ""), env("LANTHRA_SMTP_USER", ""), env("LANTHRA_SMTP_FROM", "")
	c.SMTPPassword = os.Getenv("LANTHRA_SMTP_PASSWORD")
	var err error
	if c.SMTPPort, err = intEnv("LANTHRA_SMTP_PORT", 587); err != nil {
		return err
	}
	if c.SMTPHost != "" {
		if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
			return fmt.Errorf("LANTHRA_SMTP_HOST verildi; LANTHRA_SMTP_FROM da geçerli bir e-posta adresi olmalı, %q geldi", c.SMTPFrom)
		}
	}
	c.AlertAllowPrivate = env("LANTHRA_ALERT_ALLOW_PRIVATE", "") == "1"
	return nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func intEnv(k string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s sayı olmalı, %q geldi", k, v)
	}
	return n, nil
}
