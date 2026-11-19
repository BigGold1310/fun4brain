package server

import (
	"compress/gzip"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// middleware is a handler decorator.
type middleware func(http.Handler) http.Handler

// --- request logging ------------------------------------------------------

// statusRecorder captures the status code and response size for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

// WriteHeader records the first status code written and passes it through.
func (sr *statusRecorder) WriteHeader(code int) {
	if sr.status == 0 {
		sr.status = code
	}
	sr.ResponseWriter.WriteHeader(code)
}

// Write counts the bytes written, defaulting the status to 200.
func (sr *statusRecorder) Write(b []byte) (int, error) {
	if sr.status == 0 {
		sr.status = http.StatusOK
	}
	n, err := sr.ResponseWriter.Write(b)
	sr.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (sr *statusRecorder) Unwrap() http.ResponseWriter { return sr.ResponseWriter }

// requestLog logs one line per request with slog.
func requestLog(log *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}

			next.ServeHTTP(rec, r)

			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelError
			}
			log.Log(r.Context(), level, "request",
				"method", r.Method,
				"path", r.URL.Path,
				"query", r.URL.RawQuery,
				"status", rec.status,
				"bytes", rec.bytes,
				"duration_ms", time.Since(start).Milliseconds(),
				"referer", r.Referer(),
			)
		})
	}
}

// --- panic recovery -------------------------------------------------------

// recoverPanic turns a panic in a handler into a 500 instead of a dropped
// connection, and logs it.
func recoverPanic(log *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					// http.ErrAbortHandler is a deliberate abort, not a bug,
					// so let it continue to unwind.
					if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
						panic(rec)
					}
					log.ErrorContext(r.Context(), "panic recovered",
						"path", r.URL.Path, "panic", rec)
					w.Header().Set("Connection", "close")
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// --- security headers -----------------------------------------------------

// securityHeaders sets a strict, static set of security headers.
//
// The CSP is limited to 'self' with no script sources at all: the site ships
// no JavaScript, so scripts are denied outright rather than allowed from
// 'self'. The mobile menu uses <details>/<summary>, which needs no script.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", strings.Join([]string{
			"default-src 'self'",
			"script-src 'none'",
			"style-src 'self'",
			"img-src 'self'",
			"font-src 'self'",
			"connect-src 'self'",
			"form-action 'self'",
			"base-uri 'self'",
			"frame-ancestors 'none'",
			"object-src 'none'",
		}, "; "))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=(), payment=(), usb=()")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// --- non-pretty permalink redirects ---------------------------------------

// queryRedirects handles the old non-pretty permalinks (?page_id=N, ?p=N,
// ?attachment_id=N). http.ServeMux patterns cannot match a query string, so
// these rules are applied before the mux sees the request.
func queryRedirects(rules Rules, log *slog.Logger) middleware {
	queryRules := rules.QueryRules()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" {
				q := r.URL.Query()
				for _, rule := range queryRules {
					if q.Get(rule.QueryKey) != rule.QueryValue {
						continue
					}
					switch rule.Action {
					case Action301:
						http.Redirect(w, r, rule.Target, http.StatusMovedPermanently)
					case Action410:
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						w.WriteHeader(http.StatusGone)
						_, _ = w.Write([]byte(gonePlain))
					default:
						continue
					}
					log.DebugContext(r.Context(), "query redirect matched",
						"key", rule.QueryKey, "value", rule.QueryValue, "action", rule.Action)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// gonePlain is the minimal 410 body used by queryRedirects, which runs before
// the mux and therefore outside the template-rendering path.
const gonePlain = `<!DOCTYPE html>
<html lang="de-CH"><head><meta charset="utf-8"><title>Diese Seite gibt es nicht mehr | Fun4Brain</title>
<meta name="robots" content="noindex, follow"></head>
<body><h1>Diese Seite gibt es nicht mehr</h1>
<p>Der Onlineshop wurde eingestellt. <a href="/">Zur Startseite</a></p></body></html>
`

// --- compression ----------------------------------------------------------

// gzipCompress compresses text responses with gzip.
//
// gzip, not brotli or zstd: it is in the standard library, so the binary keeps
// its only-stdlib dependency profile, and for a handful of small HTML and CSS
// documents the extra ratio of brotli is not worth a third-party dependency.
func gzipCompress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}

		gz := gzip.NewWriter(w)
		defer func() { _ = gz.Close() }()

		gw := &gzipWriter{ResponseWriter: w, gz: gz}
		next.ServeHTTP(gw, r)
	})
}

// gzipWriter compresses the body, but only for content types that benefit.
// Images, fonts and other already-compressed payloads pass through untouched.
type gzipWriter struct {
	http.ResponseWriter
	gz *gzip.Writer

	decided bool
	use     bool
}

func (gw *gzipWriter) decide() {
	if gw.decided {
		return
	}
	gw.decided = true

	ct := gw.Header().Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "text/"),
		strings.HasPrefix(ct, "application/xml"),
		strings.HasPrefix(ct, "application/json"),
		strings.HasPrefix(ct, "image/svg+xml"):
		gw.use = true
	}

	if gw.use {
		gw.Header().Del("Content-Length")
		gw.Header().Set("Content-Encoding", "gzip")
		gw.Header().Add("Vary", "Accept-Encoding")
	}
}

// WriteHeader decides whether to compress, then writes the status.
func (gw *gzipWriter) WriteHeader(code int) {
	gw.decide()
	gw.ResponseWriter.WriteHeader(code)
}

// Write sends the body through gzip when the content type benefits from it.
func (gw *gzipWriter) Write(b []byte) (int, error) {
	if !gw.decided {
		// Content-Type may still be unset; let net/http sniff it first.
		if gw.Header().Get("Content-Type") == "" {
			gw.Header().Set("Content-Type", http.DetectContentType(b))
		}
		gw.decide()
	}
	if gw.use {
		return gw.gz.Write(b)
	}
	return gw.ResponseWriter.Write(b)
}

// Flush implements http.Flusher so streaming responses are not buffered.
func (gw *gzipWriter) Flush() {
	if gw.use {
		_ = gw.gz.Flush()
	}
	if f, ok := gw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (gw *gzipWriter) Unwrap() http.ResponseWriter { return gw.ResponseWriter }

var _ io.Writer = (*gzipWriter)(nil)
