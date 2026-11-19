package templates

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/BigGold1310/fun4brain.ch/web"
)

func embeddedOptions(t *testing.T) Options {
	t.Helper()
	tmplFS, err := fs.Sub(web.FS, web.TemplatesDir)
	if err != nil {
		t.Fatalf("sub templates: %v", err)
	}
	staticFS, err := fs.Sub(web.FS, web.StaticDir)
	if err != nil {
		t.Fatalf("sub static: %v", err)
	}
	iconFS, err := fs.Sub(web.FS, web.IconsDir)
	if err != nil {
		t.Fatalf("sub icons: %v", err)
	}
	return Options{TemplateFS: tmplFS, StaticFS: staticFS, IconFS: iconFS}
}

// TestAllTemplatesParse makes a broken template fail `go test` rather than
// only failing at runtime.
func TestAllTemplatesParse(t *testing.T) {
	set, err := Load(embeddedOptions(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Every page the site serves, plus the three error pages.
	want := []string{
		"404", "410", "500",
		"agb", "datenschutzerklaerung", "eselspiel", "home", "impressum", "kontakt",
	}
	got := map[string]bool{}
	for _, name := range set.PageNames() {
		got[name] = true
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("page template %q was not parsed; parsed: %v", w, set.PageNames())
		}
	}
}

// TestIconRendersInlineSVG checks the icon helper's contract.
func TestIconRendersInlineSVG(t *testing.T) {
	out, err := renderIcon(mustIcons(t), "mail", "size-5 text-ink", "")
	if err != nil {
		t.Fatalf("renderIcon: %v", err)
	}
	html := string(out)
	for _, want := range []string{
		`<svg`,
		`viewBox="0 0 24 24"`,
		`stroke="currentColor"`,
		`class="size-5 text-ink"`,
		`aria-hidden="true"`,
		`</svg>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("icon output %q does not contain %q", html, want)
		}
	}
	if strings.Contains(html, "role=") {
		t.Error("a decorative icon must not have a role attribute")
	}
}

// TestIconLabeledIsExposedToAssistiveTech checks the labeled variant.
func TestIconLabeledIsExposedToAssistiveTech(t *testing.T) {
	out, err := renderIcon(mustIcons(t), "mail", "size-5", "E-Mail schreiben")
	if err != nil {
		t.Fatalf("renderIcon: %v", err)
	}
	html := string(out)
	if !strings.Contains(html, `role="img"`) || !strings.Contains(html, `aria-label="E-Mail schreiben"`) {
		t.Errorf("labeled icon output %q lacks role/aria-label", html)
	}
	if strings.Contains(html, `aria-hidden`) {
		t.Error("a labeled icon must not be aria-hidden")
	}
}

// TestUnknownIconIsAnError keeps a typo in a template from silently rendering
// nothing.
func TestUnknownIconIsAnError(t *testing.T) {
	if _, err := renderIcon(mustIcons(t), "does-not-exist", "", ""); err == nil {
		t.Error("renderIcon with an unknown name returned no error")
	}
}

// TestAssetIsFingerprinted checks cache busting is applied.
func TestAssetIsFingerprinted(t *testing.T) {
	staticFS, err := fs.Sub(web.FS, web.StaticDir)
	if err != nil {
		t.Fatalf("sub static: %v", err)
	}
	assets, err := fingerprint(staticFS)
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	got, ok := assets["/static/css/app.css"]
	if !ok {
		t.Fatal("app.css was not fingerprinted; run `task css` first")
	}
	if !strings.HasPrefix(got, "/static/css/app.css?v=") {
		t.Errorf("app.css fingerprint = %q, want a ?v= suffix", got)
	}
}

// TestButtonClassVariantsAreCompleteStrings guards the rule that class names
// are never assembled at runtime: each variant is one full literal, so
// Tailwind's scanner can see it.
func TestButtonClassVariantsAreCompleteStrings(t *testing.T) {
	for _, variant := range []string{"primary", "secondary", "blue", "on-dark", "link"} {
		got := buttonClass(variant)
		if got == "" {
			t.Errorf("buttonClass(%q) is empty", variant)
		}
		if !strings.Contains(got, "focus-visible:") {
			t.Errorf("buttonClass(%q) has no focus-visible ring: %q", variant, got)
		}
	}
	// Primary and secondary are tap targets and must meet the 44px minimum.
	for _, variant := range []string{"primary", "secondary", "blue", "on-dark"} {
		if !strings.Contains(buttonClass(variant), "min-h-11") {
			t.Errorf("buttonClass(%q) lacks min-h-11 (44px tap target)", variant)
		}
	}
}

func mustIcons(t *testing.T) map[string]icon {
	t.Helper()
	iconFS, err := fs.Sub(web.FS, web.IconsDir)
	if err != nil {
		t.Fatalf("sub icons: %v", err)
	}
	icons, err := loadIcons(iconFS)
	if err != nil {
		t.Fatalf("loadIcons: %v", err)
	}
	return icons
}
