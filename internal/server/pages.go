package server

// This file holds the content-bearing data for the six kept pages: their exact
// public paths, the SEO values, and the small amount of typed data the page
// templates need. Handlers are grouped per feature in handlers.go.
//
// Provenance of every value here is recorded in NOTES.md. In short:
//   - Paths come from wp_options.permalink_structure (/%postname%/) and
//     wp_posts.post_name in the MariaDB dump.
//   - Titles are the old <title> values, taken verbatim from the Wayback
//     snapshots of each page.
//   - Robots reproduces the old WordPress-core robots meta exactly.
//   - LastMod is wp_posts.post_modified from the dump.
//   - Descriptions did NOT exist on the old site (no SEO plugin was ever
//     installed), so they are newly written; see NOTES.md.

// SiteName is the WordPress blogname from the dump.
const SiteName = "Fun4Brain"

// Page describes one kept page: its route, its template and its SEO values.
type Page struct {
	// Path is the exact public path, including the trailing slash.
	Path string
	// Template is the file name (without .html) under web/templates/pages.
	Template string
	// Title is the <title>, reproduced from the old site.
	Title string
	// Description is the meta description. Newly written; see NOTES.md.
	Description string
	// Robots is the robots meta content, reproduced from the old site.
	Robots string
	// LastMod is wp_posts.post_modified, used for sitemap.xml (YYYY-MM-DD).
	LastMod string
	// NavLabel, when set, puts the page in the header navigation.
	NavLabel string
	// FooterLabel, when set, puts the page in the footer navigation.
	FooterLabel string
}

// robotsDefault is the robots meta the old site emitted on every page.
// It is WordPress core's default, not an SEO plugin value.
const robotsDefault = "max-image-preview:large"

// pages is the single source of truth for the kept URLs. Routes, the
// navigation, sitemap.xml and the URL tests are all derived from it.
//
// The order matters: the header nav and the footer nav are both rendered in
// this order. Kontakt is last so the footer reads
// "Allgemeine Geschaeftsbedingungen, Datenschutzerklaerung, Impressum,
// Kontakt", exactly as the old footer did, while the header still reads
// "Home, Eselspiel, Kontakt".
func pages() []Page {
	return []Page{
		{
			Path:     "/",
			Template: "home",
			// The old title was literally "Fun4Brain |": WordPress joined the
			// blogname with an empty blogdescription. Same shape, with the
			// tagline the old site never filled in.
			Title:       SiteName + " | Spiel mit Kopf",
			Description: "Das Eselspiel von Fun4Brain: ein lustiges Legespiel aus Holz für 4–8 Spieler. Schnell erlernt, fordert die Konzentration – Spass, Spannung, Schadenfreude.",
			Robots:      robotsDefault,
			LastMod:     "2024-11-17",
			NavLabel:    "Home",
		},
		{
			Path:        "/eselspiel/",
			Template:    "eselspiel",
			Title:       "Eselspiel | " + SiteName,
			Description: "Eselspiel – das Legespiel aus Holz mit 121 Spielsteinen für 4–8 Spieler. Beschreibung, Spielziel und die vollständigen Spielregeln.",
			Robots:      robotsDefault,
			LastMod:     "2026-10-20",
			NavLabel:    "Eselspiel",
		},
		{
			Path:        "/allgemeine-geschaeftsbedingungen/",
			Template:    "agb",
			Title:       "Allgemeine Geschäftsbedingungen | " + SiteName,
			Description: "Allgemeine Geschäftsbedingungen von fun4brain: Geltungsbereich, Vertragsabschluss, Kaufpreis, Lieferung, Gewährleistung und Gerichtsstand.",
			Robots:      robotsDefault,
			LastMod:     "2024-11-17",
			FooterLabel: "Allgemeine Geschäftsbedingungen",
		},
		{
			Path:        "/datenschutzerklaerung/",
			Template:    "datenschutzerklaerung",
			Title:       "Datenschutzerklärung | " + SiteName,
			Description: "Datenschutzerklärung von fun4brain: welche Personendaten erhoben und bearbeitet werden, zu welchem Zweck und welche Rechte Sie haben.",
			Robots:      robotsDefault,
			LastMod:     "2024-11-17",
			FooterLabel: "Datenschutzerklärung",
		},
		{
			Path:        "/impressum/",
			Template:    "impressum",
			Title:       "Impressum | " + SiteName,
			Description: "Impressum von fun4brain, Markus Näf, Bänkliholzweg 13, 8335 Hittnau.",
			Robots:      robotsDefault,
			LastMod:     "2024-11-17",
			FooterLabel: "Impressum",
		},
		{
			Path:        "/kontakt/",
			Template:    "kontakt",
			Title:       "Kontakt | " + SiteName,
			Description: "Kontakt zu fun4brain, Markus Näf in Hittnau: Adresse und E-Mail-Adresse für Fragen zum Eselspiel.",
			Robots:      robotsDefault,
			LastMod:     "2024-11-17",
			NavLabel:    "Kontakt",
			FooterLabel: "Kontakt",
		},
	}
}

// NavLink is one entry in the header or footer navigation.
type NavLink struct {
	Label string
	Path  string
	// Current marks the page being rendered, for aria-current="page".
	Current bool
}

// PageData is the data every page template receives.
//
// Page templates embed it, so a page needing extra fields (see EselspielData)
// stays typed rather than degrading to map[string]any.
type PageData struct {
	Title       string
	Description string
	Path        string
	// CanonicalURL is the absolute URL of this page; it always equals the
	// page's own URL, which the tests enforce.
	CanonicalURL string
	Robots       string
	SiteName     string
	// OGImage is an absolute URL to the Open Graph image.
	OGImage string
	Nav     []NavLink
	Footer  []NavLink
	Year    int
}

// ContactDetails holds the business contact data.
//
// Taken verbatim from the Impressum page (wp_posts ID 120). The old Kontakt
// page carried no contact details at all: it was a Divi contact form
// ([et_pb_contact_form]) and nothing else, so these are the only contact
// details the old site published.
type ContactDetails struct {
	Company   string
	LegalKind string
	Owner     string
	Street    string
	Postcode  string
	Town      string
	Email     string
}

// Contact is the published contact data of the business.
var Contact = ContactDetails{
	Company:   "fun4brain",
	LegalKind: "Einzelunternehmen",
	Owner:     "Markus Näf",
	Street:    "Bänkliholzweg 13",
	Postcode:  "8335",
	Town:      "Hittnau",
	Email:     "contact@fun4brain.ch",
}

// EselspielData adds the product facts to the common page data.
type EselspielData struct {
	PageData

	// Price is the price exactly as the old page displayed it
	// (wp_postmeta._price = 44.00 on product 25).
	Price string
	// InStock mirrors wp_postmeta._stock_status on product 25, which is
	// "outofstock" with _stock = 0 and _backorders = no.
	InStock bool
	// StockLabel is WooCommerce's own German label for the stock state, so
	// the wording is not invented.
	StockLabel string
}

// HomeData is the Home page's data. It carries the price so the product
// teaser can show it without duplicating the literal in the template.
type HomeData struct {
	PageData
	Price string
}

// KontaktData carries the contact details and the contact form onto the
// Kontakt page.
type KontaktData struct {
	PageData
	Contact ContactDetails
	// Form is nil when the contact form is off; the page then shows only
	// the address and the mailto link.
	Form *ContactForm
}

// LegalData is used by the three legal pages, whose body text is static
// markup in the template.
type LegalData struct{ PageData }
