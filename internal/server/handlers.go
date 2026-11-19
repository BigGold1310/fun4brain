package server

import (
	"bytes"
	"net/http"
	"time"
)

// --- product facts --------------------------------------------------------

const (
	// eselspielPrice is wp_postmeta._price (44.00) on product 25, formatted
	// the way the old page displayed it.
	eselspielPrice = "CHF 44.00 inkl. MwSt."
	// eselspielInStock mirrors wp_postmeta._stock_status = "outofstock".
	eselspielInStock = false
	// eselspielStockLabel is WooCommerce's own German label for the stock
	// state, so the wording is not invented.
	eselspielStockLabel = "Nicht vorrätig"
)

// --- page rendering -------------------------------------------------------

// pageHandler serves one kept page.
func (s *Server) pageHandler(p Page) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := s.pageData(p)

		var data any
		switch p.Template {
		case "home":
			data = HomeData{PageData: base, Price: eselspielPrice}
		case "eselspiel":
			data = EselspielData{
				PageData:   base,
				Price:      eselspielPrice,
				InStock:    eselspielInStock,
				StockLabel: eselspielStockLabel,
			}
		case "kontakt":
			kd := KontaktData{PageData: base, Contact: Contact}
			if s.contact != nil {
				kd.Form = s.contact.newForm()
				kd.Form.Sent = r.URL.Query().Has(sentParam)
				// The form carries a timestamp token, so it must not be
				// served from a cache.
				w.Header().Set("Cache-Control", "no-store")
			}
			data = kd
		default:
			data = LegalData{PageData: base}
		}

		s.render(w, r, http.StatusOK, p.Template, data)
	})
}

// pageData builds the data shared by every page, including the navigation
// state and the page's own canonical URL.
func (s *Server) pageData(p Page) PageData {
	var nav, footer []NavLink
	for _, other := range s.pages {
		if other.NavLabel != "" {
			nav = append(nav, NavLink{
				Label:   other.NavLabel,
				Path:    other.Path,
				Current: other.Path == p.Path,
			})
		}
		if other.FooterLabel != "" {
			footer = append(footer, NavLink{
				Label:   other.FooterLabel,
				Path:    other.Path,
				Current: other.Path == p.Path,
			})
		}
	}

	return PageData{
		Title:       p.Title,
		Description: p.Description,
		Path:        p.Path,
		// The canonical URL is always the page's own URL; enforced by tests.
		CanonicalURL: s.absURL(p.Path),
		Robots:       p.Robots,
		SiteName:     SiteName,
		OGImage:      s.absURL("/static/img/eselspiel-spielsituation.jpg"),
		Nav:          nav,
		Footer:       footer,
		Year:         time.Now().Year(),
	}
}

// render writes a page, buffering first so a template failure never produces a
// half-written response.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, page string, data any) {
	var buf bytes.Buffer
	if err := s.tmpl.Render(&buf, page, data); err != nil {
		s.log.ErrorContext(r.Context(), "render failed",
			"page", page, "path", r.URL.Path, "error", err)
		s.serveErrorPage(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		s.log.WarnContext(r.Context(), "write response failed", "path", r.URL.Path, "error", err)
	}
}

// serveErrorPage renders the 500 page. If even that fails, fall back to plain
// text so the client always gets a well-formed response.
func (s *Server) serveErrorPage(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := s.tmpl.Render(&buf, "500", s.errorPageData("Da ist etwas schiefgelaufen")); err != nil {
		s.log.ErrorContext(r.Context(), "error page render failed", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = buf.WriteTo(w)
}

// errorPageData builds page data for the 404/410/500 pages.
//
// Error pages carry no canonical URL (they are not canonical versions of
// anything) and are marked noindex so they never enter the index.
func (s *Server) errorPageData(title string) PageData {
	var nav, footer []NavLink
	for _, other := range s.pages {
		if other.NavLabel != "" {
			nav = append(nav, NavLink{Label: other.NavLabel, Path: other.Path})
		}
		if other.FooterLabel != "" {
			footer = append(footer, NavLink{Label: other.FooterLabel, Path: other.Path})
		}
	}
	return PageData{
		Title:    title + " | " + SiteName,
		Robots:   "noindex, follow",
		SiteName: SiteName,
		OGImage:  s.absURL("/static/img/eselspiel-spielsituation.jpg"),
		Nav:      nav,
		Footer:   footer,
		Year:     time.Now().Year(),
	}
}

// --- redirects, gone, not found ------------------------------------------

// redirectHandler permanently redirects to target.
func (s *Server) redirectHandler(target string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})
}

// goneHandler answers 410 for content that was deliberately removed, which
// tells search engines to drop the URL rather than keep retrying it.
func (s *Server) goneHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.render(w, r, http.StatusGone, "410", LegalData{
			PageData: s.errorPageData("Diese Seite gibt es nicht mehr"),
		})
	})
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, "404", LegalData{
		PageData: s.errorPageData("Seite nicht gefunden"),
	})
}

// --- static assets --------------------------------------------------------

// staticHandler serves the embedded (or, in dev, on-disk) static files.
//
// URLs are fingerprinted by the `asset` template function, so the content at a
// given URL never changes and can be cached for a year.
func (s *Server) staticHandler() http.Handler {
	fileServer := http.FileServerFS(s.staticFS)
	return http.StripPrefix("/static/", http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if s.cfg.IsDev() {
				w.Header().Set("Cache-Control", "no-cache")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
		}))
}

// --- operational ----------------------------------------------------------

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}
