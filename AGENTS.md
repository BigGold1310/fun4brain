# AGENTS.md

Guide for anyone (human or agent) changing the look of fun4brain.ch. Read
`README.md` first for the stack, tasks and rendering model; this file covers
**how the site should look** and the rules that keep it consistent.

The site sells one product, the **Eselspiel**, a wooden laying game. The
design has to stay recognisable as the old fun4brain site (logo, brand blue,
yellow accent) while being cleaner and easier to read.

---

## Working on styles

- Tailwind v4, CSS-first. Tokens live in `@theme` in
  `web/static/css/input.css`; there is no `tailwind.config.js`.
- `web/static/css/app.css` is generated and gitignored. Run `task css` (or
  `task dev`) after changing classes. In `ENV=prod` the binary embeds
  templates, so rebuild it before checking a change.
- Reuse comes from **Go template partials** (`web/templates/partials/`), not
  `@apply`. Custom CSS in `input.css` is limited to things utilities cannot
  express: `.prose-legal` and the `.section-nav` scroll highlighting.
- **Never build class names dynamically.** Variants are complete literal
  strings (see `buttonClass()` in `internal/templates/templates.go`) so
  Tailwind's scanner sees them.
- **No JavaScript and no inline styles.** The CSP is `script-src 'none'` and
  `style-src 'self'`. Interactive behaviour uses HTML and CSS only
  (`<details>` for the mobile menu, scroll-driven animations for the in-page
  nav).
- Mobile-first: base classes, then `sm:` / `md:` / `lg:`. Check 390px wide and
  1280px wide. No horizontal scroll.
- `go test ./...` must pass. It checks, among other things, exactly one `<h1>`
  per page and that every button variant has a focus ring and a 44px tap
  target.

---

## Brand

### Logo — do not change

`web/static/img/fun4brain-logo.png`: a light-blue head silhouette with
"FUN 4 BRAIN" in brand blue. Do not recolour, crop, redraw or replace it.

Because the logo is itself light blue and blue, it **must sit on white**. It
nearly disappears on a brand-blue background, which is why the header is white
and not the old solid blue bar.

### Colour roles

**Blue is the main colour, yellow is the accent.** Wood tones are a quiet
third colour taken from the game pieces.

| Token | Hex | Role |
| --- | --- | --- |
| `brand-blue` | `#03a9f4` | Main brand colour: header and footer rules, heading bars, nav underlines, feature icon squares. **Not for text** on white (only about 2.3:1). |
| `brand-blue-dark` | `#0b6f9c` | Blue text and links on white, footer background, `blue` buttons (white text on it passes AA). |
| `brand-blue-deep` | `#08597d` | Hover state of `blue` buttons. |
| `brand-blue-light` | `#e6f6fe` | Tinted section backgrounds ("So geht's", Eselspiel heading block). |
| `brand-yellow` | `#ffda1a` | Accent only: primary buttons, the closing call-to-action band, skip link. Always with black text. |
| `brand-yellow-dark` | `#e6c200` | Hover state of yellow buttons. |
| `wood` | `#c9a27a` | Tile badges (numbered steps). Black text on it. |
| `wood-light` | `#f3ebe1` | Fact chips, the price box on the Eselspiel page. |
| `ink` | `#000000` | Headings, body text that must stand out, button text. |
| `ink-muted` | `#4a4a4a` | Body copy. |
| `surface` | `#ffffff` | Default background, header. |
| `surface-muted` | `#f5f5f5` | Alternate section background. |
| `border-subtle` | `#d9d9d9` | Hairlines between sections and under the in-page nav. |
| `error` | `#b3261e` | Form validation: error text, invalid input borders, the error summary rule. Always with an icon and a message. |

Rules:

- If a new element needs colour, reach for blue first. Use yellow only for the
  one thing on screen the visitor should click or notice.
- At most one yellow band per page.
- Never put white text on `brand-blue` or `brand-yellow`; use black, or use
  `brand-blue-dark` as the background.
- Add new colours as tokens in `@theme`, never as arbitrary hex values in
  templates.

### Typography

- Roboto only, self-hosted (`web/static/fonts/`). No Google Fonts, no CDN.
- Headings use weight **500** (`font-medium`), set globally in `input.css`.
- Sizes:
  - Page `<h1>`: `text-4xl sm:text-5xl` (hero on the homepage goes up to
    `md:text-6xl`).
  - Section `<h2>`: use the `section-heading` partial; it renders
    `text-2xl sm:text-3xl` with the **blue bar** underneath.
  - `<h3>`: `text-lg` to `text-xl`.
  - Body: default size, `text-lg` for lead paragraphs, colour `ink-muted`.
- Small uppercase labels ("eyebrows") use `text-sm font-medium tracking-wide
  uppercase text-brand-blue-dark`.

---

## Layout

- Content width: `mx-auto max-w-5xl px-4 sm:px-6`. Long-form text (rules,
  descriptions, legal pages) narrows to `max-w-3xl`.
- Section rhythm: `py-16 md:py-24` for main sections, `py-8`–`py-12` for
  compact strips. Separate sections by alternating backgrounds (`surface`,
  `surface-muted`, `brand-blue-light`), not by borders.
- Images: `rounded-sm shadow-lg`, no border. Always give `width`, `height`
  and a German `alt` text. Below-the-fold images get `loading="lazy"`; the
  page's main image gets `fetchpriority="high"`.
- Corners are square or nearly so (`rounded-sm`, tiles `rounded-[3px]`).
  Buttons are fully square, as on the old site.

---

## Components

### Header (`partials/header.html`)

White, **sticky** (`sticky top-0 z-40`), with a 4px `brand-blue` rule along
the bottom. Logo left at `h-14`, navigation right. Its height is **84px**; the
Eselspiel in-page nav sticks at `top-21` and `html { scroll-padding-top }`
accounts for it. If you change the header height, update both.

### Navigation links (`partials/nav-link.html`)

Black text. The current page gets `aria-current="page"`, medium weight and a
4px `brand-blue` underline; hover shows a thinner blue underline. The mobile
menu is a `<details>` dropdown on white.

### Footer (`partials/footer.html`)

`brand-blue-dark` background, 4px `brand-blue` rule on top, white text, white
underlined links.

### Buttons (`partials/button.html`, `buttonClass()`)

| Variant | Use |
| --- | --- |
| `primary` | Yellow with black text and a black border. The main action of a section. One per section. |
| `blue` | Solid `brand-blue-dark` with white text. Any button on a coloured background (yellow band, `brand-blue-light`, `wood-light`). |
| `secondary` | White with black border. Secondary actions **on white backgrounds only**. |
| `on-dark` | White outline on transparent. Only over the hero photograph. |
| `link` | Inline text link style. |

Never put a white (`secondary`) button on a coloured background; it reads as
a hole in the colour. Use `blue` there.

Add a variant by adding a full literal class string to `buttonClass()` and to
the variant list in `templates_test.go`. Every button needs `min-h-11` and a
`focus-visible:` outline.

### Hero banner (homepage)

The full-width photo `eselspiel-spielsituation.jpg` as a real `<img>`
(`absolute inset-0 object-cover`), not a CSS background. Text and buttons sit
on the left in white. Scrim: an even `bg-black/55` on mobile, and on `md:` a
left-to-right gradient that leaves the tiles on the right visible. Only the
homepage uses this banner; other pages open with a plain heading block on
`brand-blue-light`.

### Feature squares (`partials/feature.html`)

Icon on a 48px `brand-blue` square with a black icon, `<h3>` title, muted one
liner. Used in a 2-column (mobile) / 4-column (desktop) strip.

### Tile badge (`partials/tile.html`)

A number styled like an Eselspiel piece: 48px `wood` square, bold black
numeral, slight `-rotate-3`, shadow. Use it for numbered steps
(`{{ template "tile" "1" }}`). It is decorative (`aria-hidden`); the step's
heading carries the meaning. Do not use it for anything that is not a sequence.

### Fact chips

Small `bg-wood-light px-3 py-1 text-sm font-medium` items in a `<ul>`, for
short facts like "121 Holzsteine", "4–8 Spieler", the price.

### Status labels

Non-clickable states such as "Nicht vorrätig" use `bg-ink/10 px-3 py-1
text-sm font-medium`: a flat, slightly darker tint of whatever background they
sit on. No border and no white fill, so they never look like a button.

### Form fields (`partials/form-field.html`)

Used by the Kontakt form, rendered from `ContactForm.Field` in
`internal/server/contact.go`. Label above, `font-medium`; input
`min-h-11 border-2 border-ink-muted bg-surface` (the border passes 3:1),
square, blue focus outline. An invalid field gets `aria-invalid`, an
`border-error` border and a message with an icon, linked by
`aria-describedby`. Errors are also listed in a summary above the form whose
items link to the fields. The form posts to `#kontaktformular`, so the
response scrolls to that summary without JavaScript. The submit button is a
real `<button>` with `buttonClass "primary"`.

### In-page navigation (Eselspiel page)

A sticky bar below the header linking to the page's `<h2>` sections. The
link of the section being read is highlighted with **CSS scroll-driven
animations** (`.section-nav` and `.spy-*` in `input.css`), with a `:target`
fallback for browsers without support. To add a section: give its `<section>`
a `spy-<id>` class, add the timeline name to `timeline-scope` and add the
matching `view-timeline-name` and `a[href="#<id>"]` rules in both the
`@supports` and the fallback block.

---

## Content and accessibility

- All page text is German (de-CH spelling: "ss", not "ß"). Keep the original
  wording from the old site; when restructuring, split paragraphs but do not
  rewrite them. New copy is fine for short UI text, but flag it for the owner.
- Exactly one `<h1>` per page, headings in order. Visually hidden headings
  (`sr-only`) are fine to label a section.
- Text contrast at least 4.5:1, UI elements at least 3:1. State is never
  shown by colour alone (the active nav link also gets weight and an
  underline).
- Every transition gets `motion-reduce:transition-none`.
- Icons come from the vendored Lucide set in `web/icons/` via
  `{{ icon "name" "classes" }}`; add new ones with `scripts/fetch-icons.sh`.
