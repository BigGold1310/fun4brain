package config

import (
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("ENV", "")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Addr != "127.0.0.1:8080" {
		t.Errorf("Addr = %q", c.Addr)
	}
	if c.BaseURL != "http://localhost:8080" {
		t.Errorf("BaseURL = %q", c.BaseURL)
	}
	// An unconfigured binary must not accidentally run in dev mode, which
	// reads templates from the working directory.
	if c.IsDev() {
		t.Error("default Env is dev, want prod")
	}
}

func TestLoadTrimsTrailingSlashFromBaseURL(t *testing.T) {
	t.Setenv("BASE_URL", "https://fun4brain.ch/")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.BaseURL != "https://fun4brain.ch" {
		t.Errorf("BaseURL = %q, want no trailing slash", c.BaseURL)
	}
}

func TestLoadRejectsBadInput(t *testing.T) {
	tests := map[string]map[string]string{
		"unknown env":  {"ENV": "staging"},
		"no scheme":    {"BASE_URL": "fun4brain.ch"},
		"wrong scheme": {"BASE_URL": "ftp://fun4brain.ch"},
		"no host":      {"BASE_URL": "https://"},
	}
	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Errorf("Load with %v returned no error", env)
			}
		})
	}
}

func TestLoadMailDefaults(t *testing.T) {
	for _, k := range []string{"SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "MAIL_FROM", "MAIL_FROM_NAME", "MAIL_TO", "FORM_SECRET"} {
		t.Setenv(k, "")
	}
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	m := c.Mail
	if m.Enabled() {
		t.Error("mail enabled without SMTP_HOST")
	}
	if m.SMTPPort != 465 || m.From != "contact@fun4brain.ch" || m.To != "contact@fun4brain.ch" || m.SMTPUsername != m.From {
		t.Errorf("unexpected defaults: %+v", m)
	}
}

func TestLoadMailRequiresPasswordWithHost(t *testing.T) {
	t.Setenv("SMTP_HOST", "mail.example.com")
	t.Setenv("SMTP_PASSWORD", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load succeeded without SMTP_PASSWORD")
	}
}

func TestLoadMailRejectsBadValues(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"SMTP_PORT", "abc"},
		{"SMTP_PORT", "70000"},
		{"MAIL_TO", "not an address"},
		{"MAIL_FROM", "Name <a@example.com>"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Errorf("Load accepted %s=%q", tc.key, tc.value)
			}
		})
	}
}

func TestMailStringHidesPassword(t *testing.T) {
	m := Mail{SMTPHost: "h", SMTPPassword: "secret-value"}
	if strings.Contains(m.String(), "secret-value") {
		t.Error("Mail.String leaks the password")
	}
}
