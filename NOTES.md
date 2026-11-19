# NOTES

Everything that needed a judgment call, that I had to write myself, or that you
should check before this goes live.

---

## 1. Things you need to check

### 1.1 All SEO text is newly written (the old site had none)

The old site had **no SEO plugin at all**. `wp_options.active_plugins` lists
only `duplicate-post`, `honeypot`, `https-redirection`, `instant-images`,
`woocommerce`, `wordpress-importer`, `wp-mail-smtp`, `wp-super-cache`,
`wpforms-lite` and `zahls-ch-payment-gateway` — no Yoast, no Rank Math, no All
in One SEO. A search of `wp_postmeta` for `_yoast_*`, `*seo*`, `*metadesc*`,
`*canonical*` and `*opengraph*` keys returned nothing.

So the following were reproduced verbatim from the old site:

| Value | Source |
| --- | --- |
| `<title>` | the old `<title>` from the Wayback snapshot of each page |
| `robots` meta | `max-image-preview:large` — WordPress core's default, on every page |
| canonical | WordPress core's own `<link rel="canonical">`, present on all pages except the front page |

and **these I had to write from scratch — please read them**:

| Page | Meta description (new) |
| --- | --- |
| `/` | Das Eselspiel von Fun4Brain: ein lustiges Legespiel aus Holz für 4–8 Spieler. Schnell erlernt, fordert die Konzentration – Spass, Spannung, Schadenfreude. |
| `/eselspiel/` | Eselspiel – das Legespiel aus Holz mit 121 Spielsteinen für 4–8 Spieler. Beschreibung, Spielziel und die vollständigen Spielregeln. |
| `/kontakt/` | Kontakt zu fun4brain, Markus Näf in Hittnau: Adresse und E-Mail-Adresse für Fragen zum Eselspiel. |
| `/allgemeine-geschaeftsbedingungen/` | Allgemeine Geschäftsbedingungen von fun4brain: Geltungsbereich, Vertragsabschluss, Kaufpreis, Lieferung, Gewährleistung und Gerichtsstand. |
| `/datenschutzerklaerung/` | Datenschutzerklärung von fun4brain: welche Personendaten erhoben und bearbeitet werden, zu welchem Zweck und welche Rechte Sie haben. |
| `/impressum/` | Impressum von fun4brain, Markus Näf, Bänkliholzweg 13, 8335 Hittnau. |

Open Graph tags also did not exist on the old site. I added the basics
(`og:type`, `og:site_name`, `og:locale`, `og:title`, `og:description`,
`og:url`, `og:image` and `twitter:card`), with `eselspiel-spielsituation.jpg`
as the shared `og:image`. **Nothing was lost by this** — there was nothing
there before.

They are all defined in one place: `pages()` in `internal/server/pages.go`.

### 1.2 The home page title — resolved

The old title was literally `Fun4Brain |`: WordPress joined the blogname with
an empty `blogdescription`, leaving a dangling separator.

Now, on your instruction, the tagline the old site never filled in:

```
Fun4Brain | Spiel mit Kopf
```

Same `blogname | tagline` shape WordPress would have produced, and it reuses
the slogan already on the site ("Eselspiel – Spiel mit Kopf", the second
section's heading on Home). It is defined once in `pages()` in
`internal/server/pages.go`; the title test reads from the same table, and
`og:title` follows it.

The other five titles are unchanged and still exactly as the old site had them.

### 1.3 Price and stock on the Eselspiel page

Per your decision, the page shows the price **plus** an out-of-stock state:

- `CHF 44.00 inkl. MwSt.` — from `wp_postmeta._price` / `_regular_price` =
  `44.00` on product 25.
- `Nicht vorrätig` — from `wp_postmeta._stock_status` = `outofstock`, with
  `_stock` = `0` and `_backorders` = `no`.

Two things worth knowing:

- The **archived page from May 2025 said `7 vorrätig`**; the database dump from
  18 Nov 2026 says out of stock. Per your source priority the local copy wins,
  so the page says out of stock.
- `Nicht vorrätig` is WooCommerce's own German string, so that wording is not
  invented. The sentence next to it inviting people to ask by e-mail **is**
  mine, because there is no shop to buy through. It reads:
  *"Haben Sie Fragen zum Eselspiel oder möchten Sie eines bestellen? Schreiben
  Sie uns – Kontaktangaben finden Sie auf der Kontaktseite."*
- The price is hardcoded in `internal/server/handlers.go` (`eselspielPrice`).
  It will go stale silently. If that bothers you, drop it.

Dropped from that page, as instructed: the add-to-cart button, the quantity
selector, the `7 vorrätig` stock count, the breadcrumb, the star rating, the
cart notice, the upsells and the related-products block.

### 1.4 The Eselspiel URL changed (your decision)

The old live URL was **`/produkt/eselspiel/`** — Eselspiel was a WooCommerce
*product* (post 25), not a page, and `wp_options.woocommerce_permalinks` sets
`product_base=produkt`. Your prompt's ServeMux example assumed `/eselspiel/`,
which never existed on the old site.

You chose to serve the page at `/eselspiel/` and 301 the old path. So:

- `GET /eselspiel/` → 200, `canonical: https://fun4brain.ch/eselspiel/`
- `GET /produkt/eselspiel/` → 301 → `/eselspiel/`

This is the one deliberate departure from "URLs stay exactly the same". It is a
clean 301 so link equity carries over, but it is a change to a live indexed
URL — worth a look in Search Console after launch.

### 1.5 Kontakt: contact form back, details from the Impressum

The old `/kontakt/` page (post 79) contained a **contact form and nothing
else** — no address, no e-mail address, no phone number. Its entire
`post_content` is a single `[et_pb_contact_form]` shortcode: **Divi's own
contact module**, not wpforms-lite (that plugin was active but had no forms).
With no `email=` attribute, Divi delivered to the WordPress admin address.
Spam protection was Divi's math captcha (on by default) plus the WP Armour
honeypot plugin, which needed JavaScript.

Mail went out through the WP Mail SMTP plugin: `mail.infomaniak.com`, port
465 (SSL), login and sender `contact@fun4brain.ch`.

**The form is back**, server-rendered and without JavaScript, sending through
the same kind of SMTP account (see `SMTP_*` / `MAIL_*` in README.md). Mail goes
from `MAIL_FROM` to `MAIL_TO` (both `contact@fun4brain.ch` by default) with the
visitor's address as `Reply-To`. Without `SMTP_HOST` the form is hidden in
production and the page shows only the details below; in `ENV=dev` it stays
visible and messages go to the server log. The field labels (`Vorname`, `Name`,
`E-Mail-Adresse`, `Betreff`, `Nachricht`) and `Senden` are the old ones,
verbatim. Spam protection: a honeypot field, a signed timestamp (a form sent
back within 3 s is dropped, one older than 2 h is shown again to re-send) and a
rate limit of 5 messages per IP and 50 in total per hour. No captcha, no
cookies.

Beside the form, the Kontakt page shows the only contact details the old site
ever published, taken verbatim from the Impressum (post 120):

```
fun4brain (Einzelunternehmen); Markus Näf; Bänkliholzweg 13; 8335 Hittnau
e-mail: contact@fun4brain.ch
```

**There was no phone number anywhere on the old site**, so the Kontakt page has
none. If you want one, add it to `Contact` in `internal/server/pages.go`.

**New copy on this page — please read:**

- Intro: *"Haben Sie eine Frage zum Eselspiel oder möchten Sie eines
  bestellen? Schreiben Sie uns über das Formular oder per E-Mail – wir melden
  uns zurück."* (without the form: *"… Schreiben Sie uns eine E-Mail – wir
  melden uns zurück."*)
- Headings `Nachricht senden`, `Adresse`, `E-Mail`.
- Under the form: *"Alle Felder sind Pflichtfelder. Ihre Angaben verwenden wir
  nur, um Ihre Anfrage zu beantworten."*
- Confirmation: *"Vielen Dank für Ihre Nachricht. Sie ist bei uns angekommen.
  Wir melden uns so bald wie möglich."*
- Error messages, all in `internal/server/contact.go`: one per field (e.g.
  *"Bitte geben Sie Ihren Vornamen ein."*), *"Bitte prüfen Sie Ihre
  Angaben."*, an expired-form message, a rate-limit message and a
  send-failure message pointing to `contact@fun4brain.ch`.

**Datenschutzerklärung:** it does not describe the contact form: what is
collected (name, e-mail, message, IP address in the mail), that it is sent by
e-mail through Infomaniak, and how long it is kept. Worth adding along with the
section 2 changes below.

**Rotate the SMTP password.** The dump stores it encrypted, but the key
(`wp_mail_smtp_mail_key`) is in the same dump, so anyone with the dump can
recover it. Set a new one at Infomaniak and pass it only as `SMTP_PASSWORD` in
the production environment.

### 1.6 Assets to confirm

All media came from the Wayback Machine, because the uploads are also inside
`sites.zip` but the archive copies were already verified against the live
pages. Please confirm these are the right files and that the alt text is
accurate:

| New path | Source | Size | Used on |
| --- | --- | --- | --- |
| `/static/img/eselspiel-spielsituation.jpg` | `uploads/2024/11/eselspiel.jpg` | 1920×1272 | Home hero, `og:image` |
| `/static/img/eselspiel-produkt.jpg` | `uploads/2024/11/eselspiel_produkt.jpg` | 800×530 | Home, Eselspiel |
| `/static/img/fun4brain-logo.png` | `uploads/2024/11/Logo-Farbig-Zeichenflaeche-2.png` | 142×143 | header |
| `/static/favicon/favicon-32x32.png` | `cropped-…-32x32.png` | 32×32 | favicon |
| `/static/favicon/apple-touch-icon.png` | `cropped-…-180x180.png` | 180×180 | iOS |
| `/static/favicon/icon-192x192.png` | `cropped-…-192x192.png` | 192×192 | Android |
| `/static/favicon/favicon.ico` | `/assets/fun4brain/img/favicons/favicon.ico` | 16/24/32/48/64 | `/favicon.ico` |
| `/static/fonts/Roboto-{Light,Regular,Medium,Bold}.woff2` | `/assets/fun4brain/fonts/roboto/` | ~49 KB each | all pages |

**Every `alt` attribute is mine.** All images on the old site had an empty or
missing `alt`. The two I wrote:

- hero: *"Mehrere Spielerinnen und Spieler legen am Tisch die Holz-Spielsteine
  des Eselspiels in Stapeln aus."*
- product: *"Das Eselspiel mit Baumwollbeutel, Spielanleitung und den
  nummerierten Spielsteinen aus Holzfaserplatten."*

Please check they actually describe the photographs.

The Roboto `.woff2` files are the ones the **pre-WordPress** site self-hosted.
The WordPress site loaded Roboto from Google Fonts; self-hosting these is how
the "no CDN" requirement is met with the same typeface.

---

## 2. Legal review

The legal text is **verbatim** from the database (`wp_posts` 3, 108, 120),
generated by `scripts/extract-legal.py` so it cannot drift. Only the formatting
changed. But the text describes a shop that no longer exists. These passages
need your (or your lawyer's) decision:

### 2.1 AGB (`/allgemeine-geschaeftsbedingungen/`, post 108)

The AGB is written end to end as the terms of an **Onlineshop that is now
gone**. Essentially the whole document is affected, in particular:

| § | Passage | What no longer exists |
| --- | --- | --- |
| 1.1 | "…alle Rechtsverhältnisse, die über den Onlineshop www.fun4brain.ch … abgeschlossen werden" | there is no Onlineshop |
| 1.5 | "Die Nutzung der im Onlineshop verfügbaren Angebote…" | — |
| 2.1 | "unverbindlichen Online-Katalog", "der im Warenkorb enthaltenen Produkte", "Auftragsbestätigung" | no catalogue, no cart, no order confirmation |
| 2.2 | "solange das Produkt über die Suchmaschine im Onlineshop auffindbar ist" | there is no search |
| 3.1 | "Die Preise im Onlineshop…" | — |
| 4.1 | "Zahlung ist nur per Vorauskasse (Banküberweisung/Kreditkarte/Twint) möglich" | no payment provider is connected (the old one was the `zahls-ch-payment-gateway` plugin) |
| 4.2–4.6 | shipping, delivery, return-postage rules | no ordering process |
| 5.1 | "Dem Käufer steht kein Widerrufsrecht zu" | — |
| 7.3 | "Gewährleistung für Outlet- und Sale-Produkte" | no such product ranges ever existed |
| 9 | points at the Datenschutzerklärung as an integral part of the AGB | still fine |

Note also §1.1 and §2.1 say **`www.fun4brain.ch`** while the canonical host is
the apex `fun4brain.ch`. Left as-is.

My suggestion: either keep the AGB as a record of the terms that applied to
past orders (with a dated note that the shop is closed), or cut it down to what
still applies. **I did not rewrite a word of it.**

### 2.2 Datenschutzerklärung (`/datenschutzerklaerung/`, post 3)

| § | Passage | What no longer exists |
| --- | --- | --- |
| 1 | address given as **"Bänkliholz*strasse* 13"** | the Impressum and the AGB both say **"Bänkliholz*weg* 13"**. See 2.3. |
| 3 | "Anmeldung zum Erhalt von Newslettern", "Background-Checks" | no newsletter |
| 4 | the entire cookie section: session and permanent cookies, "Autologin", "Warenkorb, Bestellprozesse", targeted advertising | **the new site sets no cookies at all** |
| 4 | "Wir setzten auf unseren Websites mitunter **Google Analytics**…" (long paragraph) | no analytics of any kind is loaded |
| 4 | "Plug-Ins von sozialen Netzwerken wie Facebook, Twitter, Youtube, Pinterest oder Instagram" | no social plugins |
| 4 | tracking pixels in newsletters and marketing e-mails | no newsletter |
| 5 | data shared with "Microsoft, SAP, Amazon, Salesforce.com" | no such processors |
| 9 | "Profiling" and automated evaluation for targeted advertising | no profiling |

The new site sets **no cookies**, loads **no third-party resources** and runs
**no JavaScript** (there is a test asserting all three). So the cookie and
analytics sections now describe things that do not happen. That is the most
important passage to fix, since it over-discloses.

### 2.3 Address discrepancy — resolved

The source had the company address two ways:

- Impressum (post 120): `Bänkliholzweg 13`
- AGB §1.1 (post 108): `Bänkliholzweg 13`
- Datenschutzerklärung intro (post 3): `Bänkliholz**strasse** 13`

You confirmed `…weg` is correct, so the Datenschutzerklärung now says
`Bänkliholzweg 13` in both places it names the address.

The fix lives in the `CORRECTIONS` table in `scripts/extract-legal.py`, **not**
in the generated template. Two reasons: regenerating the legal pages from the
dump cannot quietly undo it, and the correction is recorded next to its
justification. The script also **fails loudly** if the original string stops
matching the dump, so the fix can never silently become a no-op.

That table is the only place where the legal wording departs from the dump.
Everything else on those two pages is still word for word.

### 2.4 Broken URL in the original Datenschutzerklärung §5

The original text contains, as plain text (not a link):

```
https://eur-lex.europa.eu/eli/dec_ impl/2021/914/oj?
```

There is a **space inside the URL** and a trailing `?`. It is unusable as
typed. Kept verbatim; the link checker excludes it. The working address is
`https://eur-lex.europa.eu/eli/dec_impl/2021/914/oj`.

### 2.5 Link text that disagrees with its target (Datenschutzerklärung §10)

```html
<a href="https://www.edoeb.admin.ch/edoeb/de/home.html">http://www.edoeb.admin.ch</a>
```

The visible text says `http://`, the target is `https://`. Kept verbatim. I
added `rel="noopener noreferrer"` and a small external-link icon, which changes
no text.

---

## 3. Typos I fixed

Only unmistakable typos, only outside the legal pages, as instructed — plus
the one factual correction to the legal text you approved (the address, §2.3).
Nothing else in the legal pages was changed.

| Page | Original | Now | Why |
| --- | --- | --- | --- |
| Home | `Schnell , fordernd, einfach und lustig!` | `Schnell, fordernd, einfach und lustig!` | stray space before the comma |
| Home | `fast überal und immer` | `fast überall und immer` | missing `l` |

Typos I deliberately **left alone** because they are in legal text or are
wording rather than spelling:

- AGB §6.1: `ab Auslieferungslager von fun4brainauf den Kunden über` — missing
  space in `fun4brain auf`. Legal text, left verbatim.
- AGB §8.1: `soweit keine Absicht oder Grobfahrlässig seitens fun4brain`
  — `Grobfahrlässigkeit`. Legal text.
- Datenschutzerklärung intro: `EU–Datenschutz–Grundverordnung («DSBVO»)` —
  should be `DSGVO`. Legal text.
- Datenschutzerklärung §1: `folgende Kontaktdresse` — `Kontaktadresse`. Legal.
- Datenschutzerklärung §4: `Googele Analytics` and `www.googele.com` —
  `Google`. Legal text, and it is the analytics paragraph you may well delete.
- Eselspiel: `beginnend mit 1 und endet mit 20` (grammar) and `alle sich in der
  Mitte befundene Steine` (grammar) — wording, not spelling. Left as the author
  wrote them.

Tell me if you want any of these fixed and I will do it.

---

## 4. Heading structure was rebuilt (Divi got it wrong)

The old markup had broken heading order, which hurts both screen readers and
SEO. Text is unchanged; only the element levels moved.

**Home.** The old page emitted `<h2>Eselspiel - Spiel mit Kopf</h2>` *before*
`<h1>Eselspiel</h1>`. The `<h1>` text is kept as the spec requires, so the two
headings swapped position: `<h1>Eselspiel</h1>` now opens the hero, and
`<h2>Eselspiel – Spiel mit Kopf</h2>` heads the second section, which is where
its description and image already were.

**Eselspiel.** The old page emitted **eight `<h1>` elements** — Divi renders
every heading module as `h1` by default. Now:

- `<h1>` Probieren Sie’s einfach aus! *(the old first h1, so the h1 text is unchanged)*
- `<h2>` Schnell / Fordernd / Einfach / Lustig *(the four feature cards)*
- `<h2>` Beschreibung · Ziel · Spielregeln

**AGB and Datenschutzerklärung.** The original encoded section headings two
different ways in the same document — sometimes `<p>8.<strong> Haftung</strong></p>`,
sometimes `<ol start="9"><li><strong> Datenschutz</strong></li></ol>`, which
rendered as a stray single-item list. All are now `<h2>N. Title</h2>`, giving
one consistent style and real navigation landmarks. The numbering is the
original numbering.

A test (`TestEachKeptPageHasExactlyOneH1`) keeps this from regressing.

---

## 5. Decisions on the redirect table

Full table with a reason per row: [`redirects.csv`](redirects.csv). Summary:

| Action | Rows | What |
| --- | --- | --- |
| `keep` | 6 | the six kept pages, at their exact paths |
| `301` | 58 | moved content, slash-less variants, old media paths, pre-WordPress site |
| `410` | 38 | shop transaction surfaces, WordPress endpoints, feeds, API, plugin/theme assets |

102 rows in total. Rows whose `old_path` ends in `/*` cover that path and
everything beneath it, so the 102 rows account for every URL in the inventory.

Non-obvious calls:

- **`/shop/` → 301 `/eselspiel/`.** `/shop/` (page 6) was the catalogue, not a
  product page. Eselspiel was the only product ever published
  (`wp_posts`: exactly one row with `post_type=product`), so the product page
  is the closest kept content. The alternative, 410, would throw away a URL
  that still has a sensible destination.
- **`/produkt-kategorie/holzspiel/` → 301 `/eselspiel/`.** The category held
  exactly that one product.
- **`/base/events` → 301 `/`.** The pre-WordPress site had an events page with
  four photos (Koffermarkt Uster, Volketswil, Messestand Sihlcity). There is no
  events page to keep, so Home is the nearest. Those four photos are **not**
  carried over — say the word if you want an events page back.
- **`/base/showcart` → 410**, matching the treatment of the WooCommerce cart.
- **Cart, checkout, account, login, admin, feeds, API → 410, not 404.** 410
  tells search engines the URL is intentionally gone so they stop retrying;
  404 implies it might come back.
- **`/rueckerstattung_rueckgaben/` → 410.** Page 10 existed but
  `post_status=draft`, so it never had a public URL. Listed for completeness.
- **`?page_id=N` / `?p=N` / `?attachment_id=N`.** `http.ServeMux` patterns
  cannot match a query string, so these are handled by the `queryRedirects`
  middleware before the mux (`internal/server/middleware.go`).

### Old image URLs — 301 rather than serving them in place

`/wp-content/uploads/2024/11/eselspiel.jpg` and friends **301 to
`/static/img/…`** instead of being served at their old paths.

Why: the new site has one canonical place for assets, the binary embeds them
under `/static`, and a 301 still keeps image-search results and any external
hotlinks working. Serving the same bytes at two paths would mean two URLs for
one image and a second code path to maintain. All known WordPress size variants
(`-1280x848`, `-980x649`, `-480x318`, `-100x100`) redirect to the single
full-size file; the new templates use `width`/`height` plus CSS rather than
pre-scaled copies.

### Not handled by the app, by design

`http://fun4brain.ch/…` → `https://` was done by the `https-redirection`
plugin. That belongs in the TLS terminator / reverse proxy in front of this
binary, not in the app, so the app does not implement it. **Make sure your
proxy does the http→https and (if you ever add `www`) the www→apex redirect.**

---

## 6. Tooling notes

### An image optimiser was not fully available through mise

The registry on mise 2026.10.19 has **no `cwebp`, `libwebp`, `vips` or
`jpegoptim`**, and `imagemagick` is only available through the `conda` backend,
which would need conda installed first. Per your instruction to tell you rather
than silently use a system install, the pipeline is:

- **`oxipng` 10.2.1** (a real, pinned mise tool) for the PNGs — it cut the four
  PNGs by 20% (36.5 KB → 29.1 KB).
- **`scripts/imgopt`**, a ~100-line Go program using only `image/jpeg` from the
  standard library, for the JPEGs. It needs nothing but the Go toolchain that
  mise already pins.

Output is **optimised JPEG and PNG, not WebP**, which your spec allows.

Both JPEGs reported "already optimal, kept": they are already compressed
tighter than a quality-82 re-encode, so replacing them would have lost quality
for no size gain, and the script's "only write if smaller" guard kept the
originals. That also means their EXIF blocks were not stripped. If you want
WebP or EXIF stripping, the cleanest route is to install `libwebp` through aqua
directly — tell me and I will wire it up.

### `tailwindcss` is not in the mise registry shorthand

`mise registry | grep -i tailwind` returns nothing on this version. The aqua
backend works when addressed directly, so `mise.toml` pins
`"aqua:tailwindlabs/tailwindcss" = "4.3.5"`. `mise install` resolves it.

### The Typography plugin IS bundled in the standalone CLI

`@plugin "@tailwindcss/typography";` compiles with the standalone binary, so
the legal pages use real `prose` classes (wrapped in one `.prose-legal`
component) rather than a hand-written prose layer.

### Compression: gzip

`gzip`, not brotli or zstd, because it is in the standard library and keeps the
binary dependency-free. For a handful of small HTML/CSS documents brotli's
extra ratio is not worth a third-party dependency. Only text content types are
compressed; images and fonts pass through.

### No third-party Go dependencies

`go.mod` has no `require` block. Standard library only.

---

## 7. Visual comparison against the archive

I captured both sites at **390px** and **1280px** with headless Chromium and
compared them page by page (the archive via its normal replay URL, so its CSS
and images resolve). The comparison changed three things:

1. **The header and footer are a solid brand-blue bar**, not white. I had built
   them white from the Divi stylesheet before seeing them rendered; the
   screenshots showed `#03a9f4` full-bleed bars, logo left and navigation
   right in the header, copyright left and legal links right in the footer.
   Both are now reproduced.
2. **The footer link order** is AGB → Datenschutzerklärung → Impressum →
   Kontakt, which is now the order in `pages()`.
3. **The Eselspiel page opens with the Spielsteine photo full-bleed**, with
   "Probieren Sie's einfach aus!" laid over it in white. Rebuilt as a real
   `<img>` plus a scrim rather than a CSS background, so the image keeps its
   `alt` text and `width`/`height` and needs no inline style under the CSP.

What matches: the yellow square buttons with black borders and black labels,
the light-grey hero band (`#f5f5f5`), Roboto at weight 400, the two-column
image-left/text-right sections on Home, the four Eselspiel feature cards, and
the overall rhythm at both breakpoints.

### Deliberate visual differences

| What | Old | New | Why |
| --- | --- | --- | --- |
| Header/footer link colour | white on `#03a9f4` | black on `#03a9f4` | white on that blue is only **2.6:1**, well under the WCAG AA minimum of 4.5:1. The bar keeps the exact brand colour; only the text colour changes. Black on it is ~8:1. |
| Body-copy link colour | `#03a9f4` | `#0b6f9c` | same problem, ~2.3:1 on white. `#03a9f4` is kept as `--color-brand-blue` for the bars and other non-text accents. |
| Button hover | same yellow, border only | slightly darker yellow | the old hover changed only the border colour, so there was effectively no hover feedback. |
| Eselspiel headings | eight `<h1>` | one `<h1>`, then `<h2>` | see §4. |
| Home hero on mobile | slider image hidden | image stacks below the text | the old slider dropped the photo entirely on small screens. |
| Feature icons | FontAwesome glyphs via a web font | inline Lucide SVG | no icon font, per the brief. Mapping: `f0e7` bolt → `zap`, `f1e5` binoculars → `brain`, `f02d` book → `book-open`, `f0c0` users → `users`. |

The reproduction is faithful to the extracted design tokens rather than a pixel
match of Divi's markup — your brief asked for partials and utilities instead of
reproducing the page builder.

> The screenshots live outside the repo (they are build artefacts, not source).
> Regenerate them any time by running the site and pointing a browser at both
> URLs; the archive is at
> `https://web.archive.org/web/20260512015532/https://fun4brain.ch/`.

## 8. Source material is not committed

`fun4brain.ch/` (the `sites.zip`, the `.sql` and the `.gz` dump) is in
`.gitignore`. The ko image contains only the compiled binary, so it cannot
reach the image either. **The dump contains real customer orders**
(`wp_wc_orders`, `wp_wc_order_addresses`, `wp_wc_customer_lookup`) and the
WordPress user table. I read only `wp_posts`, `wp_postmeta` and `wp_options`,
and no customer data was extracted or copied anywhere.

Nothing from the old site was executed. The dump was parsed as text by
`scripts/sqlparse.py`; no PHP or JavaScript from `sites.zip` was run, and
`sites.zip` itself was only listed, never extracted.
