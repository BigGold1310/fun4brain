// Package templates loads the HTML templates and provides the template
// function map (icon, asset, year, ...).
//
// Each page is parsed as its own template set: base layout + every partial +
// exactly one page template. Parsing one page at a time means two pages can
// both define a block called "main" without colliding.
package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Set holds the parsed templates for every page.
type Set struct {
	// reload re-parses templates on every render, for ENV=dev.
	reload bool

	mu    sync.RWMutex
	pages map[string]*template.Template

	tmplFS  fs.FS
	funcs   template.FuncMap
	pageIDs []string
}

// Options configures Load.
type Options struct {
	// TemplateFS is rooted at the directory holding layouts/, partials/ and pages/.
	TemplateFS fs.FS
	// StaticFS is rooted at the directory served under /static/, used to
	// fingerprint assets for cache busting.
	StaticFS fs.FS
	// IconFS is rooted at the directory holding the Lucide *.svg files.
	IconFS fs.FS
	// Reload re-parses templates on every render (development only).
	Reload bool
}

// Load parses every page template and returns the resulting set.
func Load(opts Options) (*Set, error) {
	icons, err := loadIcons(opts.IconFS)
	if err != nil {
		return nil, fmt.Errorf("templates: load icons: %w", err)
	}
	assets, err := fingerprint(opts.StaticFS)
	if err != nil {
		return nil, fmt.Errorf("templates: fingerprint static assets: %w", err)
	}

	s := &Set{
		reload: opts.Reload,
		tmplFS: opts.TemplateFS,
		funcs:  funcMap(icons, assets),
	}
	if err := s.parse(); err != nil {
		return nil, err
	}
	return s, nil
}

// PageNames returns the parsed page names, sorted. Used by tests.
func (s *Set) PageNames() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]string(nil), s.pageIDs...)
	return out
}

func (s *Set) parse() error {
	pageFiles, err := fs.Glob(s.tmplFS, "pages/*.html")
	if err != nil {
		return fmt.Errorf("templates: glob pages: %w", err)
	}
	if len(pageFiles) == 0 {
		return fmt.Errorf("templates: no page templates found under pages/")
	}
	sort.Strings(pageFiles)

	partials, err := fs.Glob(s.tmplFS, "partials/*.html")
	if err != nil {
		return fmt.Errorf("templates: glob partials: %w", err)
	}
	sort.Strings(partials)

	pages := make(map[string]*template.Template, len(pageFiles))
	ids := make([]string, 0, len(pageFiles))
	for _, pf := range pageFiles {
		name := strings.TrimSuffix(path.Base(pf), ".html")
		files := append([]string{"layouts/base.html"}, partials...)
		files = append(files, pf)

		t, err := template.New("base.html").Funcs(s.funcs).ParseFS(s.tmplFS, files...)
		if err != nil {
			return fmt.Errorf("templates: parse page %q: %w", name, err)
		}
		pages[name] = t
		ids = append(ids, name)
	}

	s.mu.Lock()
	s.pages, s.pageIDs = pages, ids
	s.mu.Unlock()
	return nil
}

// Render executes the named page template into w.
//
// Callers are expected to render into a buffer and only write to the response
// once Render has returned without error.
func (s *Set) Render(w io.Writer, page string, data any) error {
	if s.reload {
		if err := s.parse(); err != nil {
			return err
		}
	}
	s.mu.RLock()
	t, ok := s.pages[page]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("templates: no such page template %q", page)
	}
	if err := t.ExecuteTemplate(w, "base.html", data); err != nil {
		return fmt.Errorf("templates: execute page %q: %w", page, err)
	}
	return nil
}

// --- typed arguments for partials ----------------------------------------

// Button is the argument of the "button" partial. Templates build one with
// the btn function, which keeps the partial's inputs typed.
type Button struct {
	Label string
	Href  string
	// Variant selects a full class string from buttonClass.
	Variant string
	// Icon, when set, names a Lucide icon rendered after the label.
	Icon string
}

// Feature is the argument of the "feature" partial, used for the four
// Eselspiel highlights.
type Feature struct {
	Icon  string
	Title string
	Text  string
}

// Section is the argument of the "section" partial.
type Section struct {
	ID      string
	Heading string
	// Level is the heading level to render, e.g. "h2".
	Level string
}

// --- function map ---------------------------------------------------------

func funcMap(icons map[string]icon, assets map[string]string) template.FuncMap {
	return template.FuncMap{
		// icon renders a Lucide icon inline. It is decorative by default
		// (aria-hidden="true"), which is correct whenever adjacent text
		// already carries the meaning.
		"icon": func(name, class string) (template.HTML, error) {
			return renderIcon(icons, name, class, "")
		},
		// iconLabeled renders a Lucide icon that carries meaning on its own,
		// as role="img" with an accessible name.
		"iconLabeled": func(name, class, label string) (template.HTML, error) {
			return renderIcon(icons, name, class, label)
		},
		// asset turns a public asset path into a fingerprinted one so it can
		// be served with a long cache lifetime.
		"asset": func(p string) string {
			if v, ok := assets[p]; ok {
				return v
			}
			return p
		},
		// year is the current year, for the footer copyright line.
		"year": func() int { return time.Now().Year() },
		// btn, feat and sect build the typed arguments the partials expect.
		// Templates call these instead of assembling maps, so a partial's
		// inputs stay checked by the compiler.
		"btn": func(label, href, variant string) Button {
			return Button{Label: label, Href: href, Variant: variant}
		},
		"btnIcon": func(label, href, variant, icon string) Button {
			return Button{Label: label, Href: href, Variant: variant, Icon: icon}
		},
		"feat": func(icon, title, text string) Feature {
			return Feature{Icon: icon, Title: title, Text: text}
		},
		"sect": func(id, heading, level string) Section {
			return Section{ID: id, Heading: heading, Level: level}
		},
		// buttonClass maps a variant name to a complete, static class string.
		// Class names are never assembled from fragments, so Tailwind's
		// scanner always sees the literal strings in this file.
		"buttonClass": buttonClass,
	}
}

// buttonClass returns the full Tailwind class string for a button variant.
//
// Every returned value is a complete literal: nothing is concatenated, so
// `@source` scanning of this file picks up all of them.
func buttonClass(variant string) string {
	switch variant {
	case "primary":
		return "inline-flex min-h-11 items-center justify-center gap-2 bg-brand-yellow px-6 py-3 text-base font-medium text-ink border-2 border-ink transition-colors hover:bg-brand-yellow-dark focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink motion-reduce:transition-none"
	case "secondary":
		return "inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-surface px-6 py-3 text-base font-medium text-ink transition-colors hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink motion-reduce:transition-none"
	case "blue":
		// Solid dark blue for buttons on coloured backgrounds (yellow band,
		// blue tint, wood tint), where a white button looks like a hole.
		// White on #0b6f9c is about 5.6:1.
		return "inline-flex min-h-11 items-center justify-center gap-2 border-2 border-brand-blue-dark bg-brand-blue-dark px-6 py-3 text-base font-medium text-white transition-colors hover:border-brand-blue-deep hover:bg-brand-blue-deep focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink motion-reduce:transition-none"
	case "on-dark":
		// Outline button for use over the dark hero photograph.
		return "inline-flex min-h-11 items-center justify-center gap-2 border-2 border-white bg-transparent px-6 py-3 text-base font-medium text-white transition-colors hover:bg-white/15 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white motion-reduce:transition-none"
	default:
		return "inline-flex min-h-11 items-center justify-center gap-2 text-base font-medium text-brand-blue underline underline-offset-4 hover:no-underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-blue"
	}
}

// --- icons ----------------------------------------------------------------

type icon struct {
	viewBox string
	inner   string
}

var (
	svgOpenRe  = regexp.MustCompile(`(?s)^.*?<svg([^>]*)>`)
	svgCloseRe = regexp.MustCompile(`(?s)</svg>\s*$`)
	viewBoxRe  = regexp.MustCompile(`viewBox="([^"]*)"`)
)

func loadIcons(fsys fs.FS) (map[string]icon, error) {
	if fsys == nil {
		return map[string]icon{}, nil
	}
	names, err := fs.Glob(fsys, "*.svg")
	if err != nil {
		return nil, err
	}
	out := make(map[string]icon, len(names))
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		src := string(b)
		m := svgOpenRe.FindStringSubmatch(src)
		if m == nil {
			return nil, fmt.Errorf("icon %q: no <svg> element", n)
		}
		vb := "0 0 24 24"
		if v := viewBoxRe.FindStringSubmatch(m[1]); v != nil {
			vb = v[1]
		}
		inner := svgOpenRe.ReplaceAllString(src, "")
		inner = svgCloseRe.ReplaceAllString(inner, "")
		out[strings.TrimSuffix(n, ".svg")] = icon{viewBox: vb, inner: strings.TrimSpace(inner)}
	}
	return out, nil
}

// renderIcon rebuilds the <svg> element from scratch rather than patching the
// vendored markup, so the emitted attributes are fully under our control.
func renderIcon(icons map[string]icon, name, class, label string) (template.HTML, error) {
	ic, ok := icons[name]
	if !ok {
		return "", fmt.Errorf("icon %q is not vendored in web/icons (run `task icons`)", name)
	}

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="`)
	b.WriteString(template.HTMLEscapeString(ic.viewBox))
	b.WriteString(`" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`)
	if class != "" {
		b.WriteString(` class="`)
		b.WriteString(template.HTMLEscapeString(class))
		b.WriteString(`"`)
	}
	if label == "" {
		b.WriteString(` aria-hidden="true" focusable="false"`)
	} else {
		b.WriteString(` role="img" aria-label="`)
		b.WriteString(template.HTMLEscapeString(label))
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	// The icon bodies come from the vendored Lucide files in web/icons, which
	// are reviewed, committed assets rather than user input.
	b.WriteString(ic.inner)
	b.WriteString(`</svg>`)
	return template.HTML(b.String()), nil //nolint:gosec // vendored, reviewed SVG bodies
}

// --- asset fingerprinting -------------------------------------------------

// fingerprint hashes every static file and maps its public path to a
// cache-busting URL, e.g. /static/css/app.css -> /static/css/app.css?v=1a2b3c4d.
func fingerprint(fsys fs.FS) (map[string]string, error) {
	out := map[string]string{}
	if fsys == nil {
		return out, nil
	}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		public := "/static/" + p
		out[public] = public + "?v=" + hex.EncodeToString(sum[:])[:10]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
