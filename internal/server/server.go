// Package server wires the HTTP router, middleware and page handlers.
//
// Handlers are grouped per feature (pages, SEO endpoints, redirects, static
// assets) so that a future shop can be added as its own group without
// disturbing the marketing pages. See README.md for the planned layout.
package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	fun4brain "github.com/BigGold1310/fun4brain.ch"
	"github.com/BigGold1310/fun4brain.ch/internal/config"
	"github.com/BigGold1310/fun4brain.ch/internal/mail"
	"github.com/BigGold1310/fun4brain.ch/internal/templates"
	"github.com/BigGold1310/fun4brain.ch/web"
)

// Server holds everything the HTTP handlers need.
type Server struct {
	cfg   config.Config
	log   *slog.Logger
	tmpl  *templates.Set
	pages []Page
	rules Rules

	staticFS fs.FS
	handler  http.Handler

	// contact is nil when the contact form is off (no SMTP configured).
	contact *contactFormHandler
}

// Option adjusts a Server built by New.
type Option func(*options)

type options struct {
	sender mail.Sender
	now    func() time.Time
}

// WithSender replaces the SMTP sender, e.g. with a fake in tests. It turns
// the contact form on even without SMTP configuration.
func WithSender(s mail.Sender) Option { return func(o *options) { o.sender = s } }

// WithClock replaces time.Now for the contact form's token checks.
func WithClock(now func() time.Time) Option { return func(o *options) { o.now = now } }

// New builds a Server with its routes and middleware already wired.
func New(cfg config.Config, log *slog.Logger, opts ...Option) (*Server, error) {
	o := options{now: time.Now}
	for _, opt := range opts {
		opt(&o)
	}

	tmplFS, staticFS, iconFS, err := assetFS(cfg)
	if err != nil {
		return nil, err
	}

	set, err := templates.Load(templates.Options{
		TemplateFS: tmplFS,
		StaticFS:   staticFS,
		IconFS:     iconFS,
		// In dev the templates are re-parsed per request, so editing a
		// template shows up without restarting the server.
		Reload: cfg.IsDev(),
	})
	if err != nil {
		return nil, err
	}

	rules, err := LoadRules(strings.NewReader(fun4brain.RedirectsCSV))
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:      cfg,
		log:      log,
		tmpl:     set,
		pages:    pages(),
		rules:    rules,
		staticFS: staticFS,
	}

	if err := s.checkRulesAgainstPages(); err != nil {
		return nil, err
	}

	sender := o.sender
	if sender == nil && cfg.Mail.Enabled() {
		sender = &mail.SMTPSender{
			Host:        cfg.Mail.SMTPHost,
			Port:        cfg.Mail.SMTPPort,
			ImplicitTLS: cfg.Mail.SMTPPort == 465,
			Username:    cfg.Mail.SMTPUsername,
			Password:    cfg.Mail.SMTPPassword,
		}
	}
	if sender == nil && cfg.IsDev() {
		// Locally, show the form anyway and log what would have been sent.
		sender = mail.LogSender{Log: log}
		log.Info("contact form: no SMTP_HOST, messages are logged instead of sent")
	}
	if sender != nil {
		s.contact, err = newContactFormHandler(sender,
			cfg.Mail.From, cfg.Mail.FromName, cfg.Mail.To, cfg.Mail.FormSecret, o.now)
		if err != nil {
			return nil, err
		}
	} else {
		log.Info("contact form off: SMTP_HOST is not set")
	}

	mux, err := s.routes()
	if err != nil {
		return nil, err
	}

	// Outermost middleware runs first.
	s.handler = recoverPanic(s.log)(
		requestLog(s.log)(
			securityHeaders(
				queryRedirects(s.rules, s.log)(
					gzipCompress(mux),
				),
			),
		),
	)
	return s, nil
}

// ServeHTTP makes Server an http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// Pages exposes the kept-page table for tests.
func (s *Server) Pages() []Page { return s.pages }

// Rules exposes the parsed redirect table for tests.
func (s *Server) Rules() Rules { return s.rules }

// assetFS picks the template, static and icon filesystems for the current
// environment. This is the single dev/prod switch: dev reads from disk,
// prod reads from the filesystem embedded in the binary.
func assetFS(cfg config.Config) (tmplFS, staticFS, iconFS fs.FS, err error) {
	if cfg.IsDev() {
		for _, dir := range []string{web.TemplatesDir, web.StaticDir, web.IconsDir} {
			if _, statErr := os.Stat("web/" + dir); statErr != nil {
				return nil, nil, nil, fmt.Errorf(
					"server: ENV=dev reads assets from ./web, but web/%s is not readable from the current directory: %w", dir, statErr)
			}
		}
		return os.DirFS("web/" + web.TemplatesDir),
			os.DirFS("web/" + web.StaticDir),
			os.DirFS("web/" + web.IconsDir), nil
	}

	if tmplFS, err = fs.Sub(web.FS, web.TemplatesDir); err != nil {
		return nil, nil, nil, err
	}
	if staticFS, err = fs.Sub(web.FS, web.StaticDir); err != nil {
		return nil, nil, nil, err
	}
	if iconFS, err = fs.Sub(web.FS, web.IconsDir); err != nil {
		return nil, nil, nil, err
	}
	return tmplFS, staticFS, iconFS, nil
}

// routes registers every pattern. Page and redirect patterns are registered as
// exact matches ("{$}") so that a subtree rule never swallows a page URL.
func (s *Server) routes() (http.Handler, error) {
	mux := http.NewServeMux()
	seen := map[string]string{}

	register := func(pattern, what string) error {
		if prev, dup := seen[pattern]; dup {
			return fmt.Errorf("server: pattern %q registered twice (%s and %s)", pattern, prev, what)
		}
		seen[pattern] = what
		return nil
	}

	// --- kept pages -------------------------------------------------------
	for _, p := range s.pages {
		pattern := "GET " + p.Path + "{$}"
		if err := register(pattern, "page "+p.Path); err != nil {
			return nil, err
		}
		mux.Handle(pattern, s.pageHandler(p))
	}

	// --- contact form ------------------------------------------------------
	// Only registered when mail can be sent; otherwise a POST stays 405.
	if s.contact != nil {
		pattern := "POST " + s.kontaktPage().Path + "{$}"
		if err := register(pattern, "contact form"); err != nil {
			return nil, err
		}
		mux.HandleFunc(pattern, s.handleKontaktPost)
	}

	// --- static assets ----------------------------------------------------
	if err := register("GET /static/", "static assets"); err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", s.staticHandler())

	// --- operational and SEO endpoints -----------------------------------
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /healthz":     s.handleHealthz,
		"GET /robots.txt":  s.handleRobotsTxt,
		"GET /sitemap.xml": s.handleSitemapXML,
		"GET /favicon.ico": s.handleFaviconICO,
	} {
		if err := register(pattern, "endpoint"); err != nil {
			return nil, err
		}
		mux.HandleFunc(pattern, h)
	}

	// --- redirect / gone table -------------------------------------------
	for _, rule := range s.rules.PathRules() {
		if rule.Action == ActionKeep {
			continue // served by a page handler above
		}

		pattern := "GET " + rule.OldPath
		if rule.Prefix {
			// A subtree pattern: matches OldPath and everything beneath it.
			pattern = "GET " + rule.OldPath
		} else if strings.HasSuffix(rule.OldPath, "/") {
			pattern += "{$}"
		}
		if err := register(pattern, "rule "+rule.OldPath); err != nil {
			return nil, err
		}

		switch rule.Action {
		case Action301:
			mux.Handle(pattern, s.redirectHandler(rule.Target))
		case Action410:
			mux.Handle(pattern, s.goneHandler())
		}
	}

	// --- everything else --------------------------------------------------
	// Registered for GET (and therefore HEAD) only. A different method on a
	// path that a pattern above matches then gets 405 from ServeMux rather
	// than being swallowed by this catch-all.
	mux.HandleFunc("GET /", s.handleNotFound)

	return mux, nil
}

// checkRulesAgainstPages makes sure redirects.csv and the page table agree:
// every keep row must have a page, and every page must have a keep row.
func (s *Server) checkRulesAgainstPages() error {
	pageByPath := map[string]bool{}
	for _, p := range s.pages {
		pageByPath[p.Path] = true
	}
	keptByPath := map[string]bool{}
	for _, r := range s.rules.Keep() {
		keptByPath[r.OldPath] = true
		if !pageByPath[r.OldPath] {
			return fmt.Errorf("server: redirects.csv marks %q as keep, but no page serves it", r.OldPath)
		}
	}
	for _, p := range s.pages {
		if !keptByPath[p.Path] {
			return fmt.Errorf("server: page %q is served but has no keep row in redirects.csv", p.Path)
		}
	}
	return nil
}

// absURL turns a site-rooted path into an absolute URL using BASE_URL.
func (s *Server) absURL(p string) string {
	return s.cfg.BaseURL + p
}
