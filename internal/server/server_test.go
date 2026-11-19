package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/BigGold1310/fun4brain.ch/internal/config"
)

const testBaseURL = "https://fun4brain.ch"

// newTestServer builds a server in prod mode, so it reads the embedded
// filesystem and the test does not depend on the working directory.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Config{
		Addr:    "127.0.0.1:0",
		BaseURL: testBaseURL,
		Env:     config.EnvProd,
	}
	srv, err := New(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	return srv
}

// response is a fully-read response: the body is drained and closed by get,
// so tests never leak one.
type response struct {
	Status int
	Header http.Header
	Body   string
}

// get performs a GET without following redirects and reads the whole response.
func get(t *testing.T, srv *Server, target string) response {
	t.Helper()
	return do(t, srv, http.MethodGet, target)
}

func do(t *testing.T, srv *Server, method, target string) response {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	res := rec.Result()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", method, target, err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatalf("%s %s: close body: %v", method, target, err)
	}
	return response{Status: res.StatusCode, Header: res.Header, Body: string(b)}
}

// --- kept pages -----------------------------------------------------------

// TestKeptPagesReturn200WithExpectedTitle checks that every page the old site
// published and the new site keeps is served at its exact path, with the
// <title> the old site used.
func TestKeptPagesReturn200WithExpectedTitle(t *testing.T) {
	srv := newTestServer(t)

	for _, p := range srv.Pages() {
		t.Run(p.Path, func(t *testing.T) {
			resp := get(t, srv, p.Path)
			if resp.Status != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", p.Path, resp.Status)
			}
			html := resp.Body

			if got, want := extractTitle(html), p.Title; got != want {
				t.Errorf("GET %s: <title> = %q, want %q", p.Path, got, want)
			}
			if got, want := extractCanonical(html), testBaseURL+p.Path; got != want {
				t.Errorf("GET %s: canonical = %q, want %q", p.Path, got, want)
			}
			if got, want := extractMeta(html, "robots"), p.Robots; got != want {
				t.Errorf("GET %s: robots = %q, want %q", p.Path, got, want)
			}
			if got := extractMeta(html, "description"); got != p.Description {
				t.Errorf("GET %s: description = %q, want %q", p.Path, got, p.Description)
			}
			if !strings.Contains(html, `<html lang="de-CH">`) {
				t.Errorf("GET %s: missing <html lang=\"de-CH\">", p.Path)
			}
		})
	}
}

// TestKeptPagesCanonicalEqualsOwnURL states the invariant separately from the
// per-page assertions above: a page's canonical link always points at itself.
func TestKeptPagesCanonicalEqualsOwnURL(t *testing.T) {
	srv := newTestServer(t)
	for _, p := range srv.Pages() {
		resp := get(t, srv, p.Path)
		got := extractCanonical(resp.Body)
		if want := testBaseURL + p.Path; got != want {
			t.Errorf("%s: canonical = %q, want its own URL %q", p.Path, got, want)
		}
	}
}

// TestEachKeptPageHasExactlyOneH1 guards the heading order that the Divi theme
// got wrong: the old Eselspiel page emitted eight <h1> elements and the old
// home page put an <h2> before its <h1>.
func TestEachKeptPageHasExactlyOneH1(t *testing.T) {
	srv := newTestServer(t)
	h1Re := regexp.MustCompile(`(?is)<h1[\s>]`)
	for _, p := range srv.Pages() {
		resp := get(t, srv, p.Path)
		if n := len(h1Re.FindAllString(resp.Body, -1)); n != 1 {
			t.Errorf("%s: found %d <h1> elements, want exactly 1", p.Path, n)
		}
	}
}

// --- redirect table -------------------------------------------------------

// TestRedirectRulesReturn301 walks every 301 row of redirects.csv and checks
// the status and the Location header.
func TestRedirectRulesReturn301(t *testing.T) {
	srv := newTestServer(t)

	for _, rule := range srv.Rules().Redirects() {
		target := rule.Target
		for _, probe := range probePaths(rule) {
			t.Run(probe, func(t *testing.T) {
				resp := get(t, srv, probe)
				if resp.Status != http.StatusMovedPermanently {
					t.Fatalf("GET %s: status = %d, want 301", probe, resp.Status)
				}
				if got := resp.Header.Get("Location"); got != target {
					t.Errorf("GET %s: Location = %q, want %q", probe, got, target)
				}
			})
		}
	}
}

// TestGoneRulesReturn410 walks every 410 row of redirects.csv.
func TestGoneRulesReturn410(t *testing.T) {
	srv := newTestServer(t)

	for _, rule := range srv.Rules().Gone() {
		for _, probe := range probePaths(rule) {
			t.Run(probe, func(t *testing.T) {
				resp := get(t, srv, probe)
				if resp.Status != http.StatusGone {
					t.Errorf("GET %s: status = %d, want 410", probe, resp.Status)
				}
			})
		}
	}
}

// probePaths turns a rule into the concrete request paths to test. A subtree
// rule is probed both at its own path and one level below it; a query rule is
// probed as "/?key=value".
func probePaths(rule Rule) []string {
	if rule.QueryKey != "" {
		return []string{"/?" + rule.QueryKey + "=" + rule.QueryValue}
	}
	if rule.Prefix {
		return []string{rule.OldPath + "irgendwas"}
	}
	return []string{rule.OldPath}
}

// TestEveryKeptRuleIsServed checks redirects.csv and the page table agree.
// server.New already enforces this; this test states it as a requirement.
func TestEveryKeptRuleIsServed(t *testing.T) {
	srv := newTestServer(t)
	keep := srv.Rules().Keep()
	if len(keep) != len(srv.Pages()) {
		t.Fatalf("redirects.csv has %d keep rows but %d pages are served", len(keep), len(srv.Pages()))
	}
	for _, rule := range keep {
		resp := get(t, srv, rule.OldPath)
		if resp.Status != http.StatusOK {
			t.Errorf("keep row %s: status = %d, want 200", rule.OldPath, resp.Status)
		}
	}
}

// TestRedirectTableCoversNoPathTwice makes sure no path is listed twice with
// conflicting actions.
func TestRedirectTableCoversNoPathTwice(t *testing.T) {
	srv := newTestServer(t)
	seen := map[string]Action{}
	for _, r := range srv.Rules() {
		key := r.OldPath
		if r.QueryKey != "" {
			key = "?" + r.QueryKey + "=" + r.QueryValue
		} else if r.Prefix {
			key += "*"
		}
		if prev, dup := seen[key]; dup {
			t.Errorf("redirects.csv lists %q twice (%s and %s)", key, prev, r.Action)
		}
		seen[key] = r.Action
	}
}

// --- not found, health ----------------------------------------------------

func TestUnknownRoutesReturn404(t *testing.T) {
	srv := newTestServer(t)
	for _, p := range []string{
		"/gibt-es-nicht/",
		"/eselspiel/unterseite/", // exact-match patterns must not match subtrees
		"/kontakt/formular/",
		"/impressum/x",
		"/zufall",
	} {
		resp := get(t, srv, p)
		if resp.Status != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", p, resp.Status)
		}
	}
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t)
	resp := get(t, srv, "/healthz")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	if got := strings.TrimSpace(resp.Body); got != "ok" {
		t.Errorf("body = %q, want %q", got, "ok")
	}
}

func TestPostToPageIsRejected(t *testing.T) {
	srv := newTestServer(t)
	resp := do(t, srv, http.MethodPost, "/eselspiel/")
	if resp.Status != http.StatusMethodNotAllowed {
		t.Errorf("POST /eselspiel/: status = %d, want 405", resp.Status)
	}
}

// --- SEO endpoints --------------------------------------------------------

func TestSitemapListsEveryKeptPage(t *testing.T) {
	srv := newTestServer(t)
	resp := get(t, srv, "/sitemap.xml")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	xml := resp.Body
	for _, p := range srv.Pages() {
		loc := "<loc>" + testBaseURL + p.Path + "</loc>"
		if !strings.Contains(xml, loc) {
			t.Errorf("sitemap.xml is missing %s", loc)
		}
		if p.LastMod != "" && !strings.Contains(xml, "<lastmod>"+p.LastMod+"</lastmod>") {
			t.Errorf("sitemap.xml is missing lastmod %s for %s", p.LastMod, p.Path)
		}
	}
	// Removed URLs must never appear in the sitemap.
	for _, gone := range []string{"/warenkorb/", "/mein-konto/", "/produkt/eselspiel/"} {
		if strings.Contains(xml, testBaseURL+gone+"<") {
			t.Errorf("sitemap.xml must not list removed URL %s", gone)
		}
	}
}

func TestRobotsTxtReferencesSitemap(t *testing.T) {
	srv := newTestServer(t)
	resp := get(t, srv, "/robots.txt")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Status)
	}
	txt := resp.Body
	if want := "Sitemap: " + testBaseURL + "/sitemap.xml"; !strings.Contains(txt, want) {
		t.Errorf("robots.txt does not contain %q:\n%s", want, txt)
	}
}

// --- security headers -----------------------------------------------------

func TestSecurityHeaders(t *testing.T) {
	srv := newTestServer(t)
	resp := get(t, srv, "/")

	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
		"X-Frame-Options":        "DENY",
	} {
		if got := resp.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q does not contain %q", csp, want)
		}
	}
}

// --- no external resources ------------------------------------------------

// resourceRefRe matches the attributes through which a page can pull in a
// subresource: src/srcset on any element, and href on <link>. A plain <a href>
// is deliberately excluded: the legal pages quote outbound links (edoeb.admin.ch,
// eur-lex.europa.eu) as part of their verbatim text, and a link is not a
// resource the browser fetches.
var (
	resourceRefRe = regexp.MustCompile(`(?is)\s(?:src|srcset)="([^"]*)"`)
	linkHrefRe    = regexp.MustCompile(`(?is)<link\b[^>]*\bhref="([^"]*)"`)
	cssURLRe      = regexp.MustCompile(`(?is)url\(\s*['"]?([^'")]+)`)
	iframeRe      = regexp.MustCompile(`(?is)<(?:iframe|object|embed)\b`)
)

// TestRenderedPagesReferenceNoExternalResources makes sure no page pulls in a
// third-party script, stylesheet, font or image: everything is self-hosted.
func TestRenderedPagesReferenceNoExternalResources(t *testing.T) {
	srv := newTestServer(t)

	paths := make([]string, 0, len(srv.Pages())+3)
	for _, p := range srv.Pages() {
		paths = append(paths, p.Path)
	}
	paths = append(paths, "/gibt-es-nicht/", "/warenkorb/")

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			html := get(t, srv, path).Body

			var refs []string
			for _, re := range []*regexp.Regexp{resourceRefRe, linkHrefRe, cssURLRe} {
				for _, m := range re.FindAllStringSubmatch(html, -1) {
					refs = append(refs, strings.TrimSpace(m[1]))
				}
			}

			for _, ref := range refs {
				switch {
				case strings.HasPrefix(ref, "/"):
					// Same-origin, root-relative: fine.
				case strings.HasPrefix(ref, "data:"):
					// Inlined: fine.
				case strings.HasPrefix(ref, testBaseURL):
					// The site's own absolute URL (og:image): fine.
				default:
					t.Errorf("%s loads subresource from a non-local reference %q", path, ref)
				}
			}

			// A stray <script> would also violate the CSP; assert there is none.
			if strings.Contains(strings.ToLower(html), "<script") {
				t.Errorf("%s contains a <script> element; the site ships no JavaScript", path)
			}
			if iframeRe.MatchString(html) {
				t.Errorf("%s embeds an <iframe>/<object>/<embed>", path)
			}
		})
	}
}

// TestOpenGraphImageIsAbsoluteAndLocal checks the one absolute URL that must
// be absolute (Open Graph requires it) still points at our own host.
func TestOpenGraphImageIsAbsoluteAndLocal(t *testing.T) {
	srv := newTestServer(t)
	html := get(t, srv, "/").Body
	re := regexp.MustCompile(`(?is)<meta\s+property="og:image"\s+content="([^"]*)"`)
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatal("home page has no og:image")
	}
	if !strings.HasPrefix(m[1], testBaseURL+"/static/") {
		t.Errorf("og:image = %q, want a %s/static/... URL", m[1], testBaseURL)
	}
}

// --- helpers --------------------------------------------------------------

var (
	titleRe     = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	canonicalRe = regexp.MustCompile(`(?is)<link\s+rel="canonical"\s+href="([^"]*)"`)
)

func extractTitle(html string) string {
	if m := titleRe.FindStringSubmatch(html); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func extractCanonical(html string) string {
	if m := canonicalRe.FindStringSubmatch(html); m != nil {
		return m[1]
	}
	return ""
}

func extractMeta(html, name string) string {
	re := regexp.MustCompile(`(?is)<meta\s+name="` + regexp.QuoteMeta(name) + `"\s+content="([^"]*)"`)
	if m := re.FindStringSubmatch(html); m != nil {
		return m[1]
	}
	return ""
}
