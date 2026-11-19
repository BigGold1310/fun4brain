// Package config loads the server configuration from environment variables.
//
// Environment variables are the only configuration source: there is no .env
// file and no config-parsing dependency. Locally the variables come from
// mise.local.toml; in production they come from the host environment.
package config

import (
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Env describes which mode the server runs in.
type Env string

const (
	// EnvDev reads templates from disk so edits show without a rebuild.
	EnvDev Env = "dev"
	// EnvProd serves templates and assets from the embedded filesystem.
	EnvProd Env = "prod"
)

// Config holds every runtime setting the server needs.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. "127.0.0.1:8080".
	Addr string
	// BaseURL is the absolute, scheme-qualified site root with no trailing
	// slash, e.g. "https://fun4brain.ch". Canonical links, Open Graph URLs
	// and sitemap.xml are built from it.
	BaseURL string
	// Env selects dev or prod behavior.
	Env Env
	// Mail configures the contact form. With no SMTP host the form is off and
	// the Kontakt page shows only the address and the mailto link.
	Mail Mail
}

// Mail holds the SMTP account the contact form sends through, and the
// addresses it sends from and to.
//
// The old WordPress site sent through mail.infomaniak.com:465 (SSL), logged
// in as contact@fun4brain.ch; see NOTES.md.
type Mail struct {
	// SMTPHost is the SMTP server, e.g. "mail.infomaniak.com". Empty turns
	// the contact form off.
	SMTPHost string
	// SMTPPort is 465 for implicit TLS, anything else uses STARTTLS.
	SMTPPort int
	// SMTPUsername defaults to From.
	SMTPUsername string
	// SMTPPassword must never be logged.
	SMTPPassword string
	// From is the envelope and header sender.
	From string
	// FromName is the display name of the sender.
	FromName string
	// To receives the contact form messages.
	To string
	// FormSecret signs the form timestamp token. Empty means a random key
	// per process.
	FormSecret string
}

// Enabled reports whether the contact form can send mail.
func (m Mail) Enabled() bool { return m.SMTPHost != "" }

// String hides the password, so a logged Config never leaks it.
func (m Mail) String() string {
	return fmt.Sprintf("{SMTPHost:%s SMTPPort:%d SMTPUsername:%s From:%s To:%s}",
		m.SMTPHost, m.SMTPPort, m.SMTPUsername, m.From, m.To)
}

// IsDev reports whether the server runs in development mode.
func (c Config) IsDev() bool { return c.Env == EnvDev }

// Load reads the configuration from the environment and validates it.
//
// ADDR defaults to 127.0.0.1:8080, BASE_URL to http://localhost:8080 and ENV
// to prod, so an unconfigured binary still starts in a safe mode.
func Load() (Config, error) {
	c := Config{
		Addr:    envOr("ADDR", "127.0.0.1:8080"),
		BaseURL: strings.TrimRight(envOr("BASE_URL", "http://localhost:8080"), "/"),
		Env:     Env(strings.ToLower(envOr("ENV", string(EnvProd)))),
	}

	switch c.Env {
	case EnvDev, EnvProd:
	default:
		return Config{}, fmt.Errorf("config: ENV must be %q or %q, got %q", EnvDev, EnvProd, c.Env)
	}

	if c.Addr == "" {
		return Config{}, fmt.Errorf("config: ADDR must not be empty")
	}

	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return Config{}, fmt.Errorf("config: BASE_URL %q is not a valid URL: %w", c.BaseURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Config{}, fmt.Errorf("config: BASE_URL must start with http:// or https://, got %q", c.BaseURL)
	}
	if u.Host == "" {
		return Config{}, fmt.Errorf("config: BASE_URL %q has no host", c.BaseURL)
	}

	if c.Mail, err = loadMail(); err != nil {
		return Config{}, err
	}

	return c, nil
}

func loadMail() (Mail, error) {
	m := Mail{
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPUsername: os.Getenv("SMTP_USERNAME"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		From:         envOr("MAIL_FROM", "contact@fun4brain.ch"),
		FromName:     envOr("MAIL_FROM_NAME", "Fun4Brain"),
		To:           envOr("MAIL_TO", "contact@fun4brain.ch"),
		FormSecret:   os.Getenv("FORM_SECRET"),
	}

	port, err := strconv.Atoi(envOr("SMTP_PORT", "465"))
	if err != nil || port < 1 || port > 65535 {
		return Mail{}, fmt.Errorf("config: SMTP_PORT must be a port number, got %q", os.Getenv("SMTP_PORT"))
	}
	m.SMTPPort = port

	for key, v := range map[string]string{"MAIL_FROM": m.From, "MAIL_TO": m.To} {
		a, err := mail.ParseAddress(v)
		if err != nil || a.Name != "" || a.Address != v {
			return Mail{}, fmt.Errorf("config: %s must be a plain e-mail address, got %q", key, v)
		}
	}
	if strings.ContainsAny(m.FromName, "\r\n") {
		return Mail{}, fmt.Errorf("config: MAIL_FROM_NAME must be a single line")
	}

	if m.SMTPUsername == "" {
		m.SMTPUsername = m.From
	}
	if m.Enabled() && m.SMTPPassword == "" {
		return Mail{}, fmt.Errorf("config: SMTP_HOST is set, so SMTP_PASSWORD is required")
	}

	return m, nil
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
