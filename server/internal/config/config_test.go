package config

import (
	"strings"
	"testing"
)

func TestAlertSettings(t *testing.T) {
	t.Setenv("LANTHRA_DATA_DIR", t.TempDir())
	c, err := Load()
	if err != nil || c.SMTPHost != "" || c.PublicURL != "" || c.SMTPPort != 587 || c.AlertAllowPrivate {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	t.Setenv("LANTHRA_PUBLIC_URL", "https://lanthra.example.com/")
	t.Setenv("LANTHRA_SMTP_HOST", "smtp.example.com")
	t.Setenv("LANTHRA_SMTP_FROM", "Lanthra <alerts@example.com>")
	if c, err = Load(); err != nil || c.PublicURL != "https://lanthra.example.com" {
		t.Fatalf("%+v, %v", c, err)
	}
	for _, bad := range []struct{ key, value string }{
		{"LANTHRA_PUBLIC_URL", "lanthra.example.com"},
		{"LANTHRA_SMTP_FROM", ""},
		{"LANTHRA_SMTP_PORT", "abc"},
	} {
		t.Run(bad.key, func(t *testing.T) {
			t.Setenv(bad.key, bad.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), bad.key) {
				t.Errorf("%s=%q: %v", bad.key, bad.value, err)
			}
		})
	}
}
