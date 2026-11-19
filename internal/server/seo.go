package server

import (
	"encoding/xml"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

// handleRobotsTxt serves robots.txt.
//
// The disallow list mirrors the 410 rules: there is no point in crawlers
// retrying the removed shop endpoints. The sitemap is advertised absolutely,
// as the sitemap protocol requires.
func (s *Server) handleRobotsTxt(w http.ResponseWriter, _ *http.Request) {
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	b.WriteString("Allow: /\n")
	for _, p := range []string{
		"/warenkorb/",
		"/kasse/",
		"/mein-konto/",
		"/wp-admin/",
		"/wp-json/",
		"/wp-login.php",
		"/xmlrpc.php",
	} {
		fmt.Fprintf(&b, "Disallow: %s\n", p)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Sitemap: %s\n", s.absURL("/sitemap.xml"))

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(b.String()))
}

// urlSet and sitemapURL model the sitemaps.org 0.9 schema.
type urlSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// handleSitemapXML serves a sitemap built from the kept pages, with lastmod
// taken from wp_posts.post_modified in the old database.
func (s *Server) handleSitemapXML(w http.ResponseWriter, r *http.Request) {
	set := urlSet{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, p := range s.pages {
		set.URLs = append(set.URLs, sitemapURL{
			Loc:     s.absURL(p.Path),
			LastMod: p.LastMod,
		})
	}

	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		s.log.ErrorContext(r.Context(), "sitemap marshal failed", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(body)
	_, _ = w.Write([]byte("\n"))
}

// handleFaviconICO serves the classic favicon from the root, where browsers
// and older crawlers look for it even when the page declares icons.
func (s *Server) handleFaviconICO(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.staticFS, "favicon/favicon.ico")
	if err != nil {
		s.log.ErrorContext(r.Context(), "favicon missing", "error", err)
		s.handleNotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = w.Write(b)
}
