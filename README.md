# fun4brain.ch

The fun4brain.ch website: six German pages, server-rendered by a single Go
binary, styled with Tailwind CSS v4. No database, no JavaScript, no runtime
dependencies.

It replaces a WordPress 6.7 / Divi / WooCommerce installation. The shop is
gone; every URL the old site published is still accounted for. See
[`NOTES.md`](NOTES.md) for the migration decisions and
[`redirects.csv`](redirects.csv) for the URL table.

---

## First run

Everything is installed through [mise](https://mise.jdx.dev). No tool is taken
from your system.

```bash
mise trust                                  # trust this repo's mise.toml
mise install                                # install the pinned toolchain
cp mise.local.toml.example mise.local.toml  # your local env (gitignored)
task dev                                    # Tailwind watcher + auto-restarting server
```

Then open <http://localhost:8080>.

`mise install` is the only setup step: it installs Go, the Tailwind standalone
CLI, golangci-lint, lychee, oxipng and [Task](https://taskfile.dev) at the exact
versions pinned in [`mise.toml`](mise.toml).

Run `task` from a shell with [mise activated](https://mise.jdx.dev/getting-started.html#activate-mise)
(so the pinned tools and `mise.toml` / `mise.local.toml` env are on hand), or
prefix it: `mise exec -- task dev`.

If `mise` itself is missing: `curl https://mise.run | sh`.

---

## Tasks

| Task | What it does |
| --- | --- |
| `task dev` | Tailwind in watch mode plus a server that restarts on Go / `redirects.csv` changes |
| `task css` | Build `web/static/css/app.css` once, minified |
| `task css:watch` | Rebuild the stylesheet on change |
| `task build` | Build the stylesheet, then `bin/fun4brain` |
| `task run` | Build and run |
| `task test` | `go test ./...` |
| `task lint` | golangci-lint + `go vet` + gofmt check |
| `task fmt` | Format all Go code |
| `task icons` | Re-download the Lucide icons used (pinned tag) |
| `task images` | Optimise `web/static` images (oxipng + `scripts/imgopt`) |
| `task links` | Start the server and crawl it with lychee |
| `task check` | lint + test + build + links — the full gate |

Tasks live in [`Taskfile.yml`](Taskfile.yml); `task --list` shows them with
descriptions.

In `task dev` there is no live-reload tool: with `ENV=dev` templates, CSS and
icons are read from disk on every request, so only Go code and the embedded
`redirects.csv` need a restart, which Task's own `--watch` handles.

---

## Configuration

The app reads **environment variables only**. There is no `.env` file and no
config-parsing library. Locally they come from `mise.local.toml`; in production
they come from the host environment.

| Variable | Default | Meaning |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | listen address |
| `BASE_URL` | `http://localhost:8080` | absolute site root, no trailing slash. Used for canonical links, `og:url` and `sitemap.xml` |
| `ENV` | `prod` | `dev` reads templates and assets from `./web` so edits show without a rebuild; `prod` serves them from the embedded filesystem |
| `SMTP_HOST` | – | SMTP server for the contact form, e.g. `mail.infomaniak.com`. **Unset turns the form off** in `prod`; `/kontakt/` then shows only the address and the e-mail link. In `dev` the form stays on and messages are written to the server log instead of being sent |
| `SMTP_PORT` | `465` | `465` = implicit TLS; any other port (e.g. `587`) must offer STARTTLS. Credentials are never sent unencrypted |
| `SMTP_USERNAME` | value of `MAIL_FROM` | SMTP login |
| `SMTP_PASSWORD` | – | SMTP password; required when `SMTP_HOST` is set. Set it in the host environment only, never in a committed file |
| `MAIL_FROM` | `contact@fun4brain.ch` | sender address of contact form mails |
| `MAIL_FROM_NAME` | `Fun4Brain` | sender display name |
| `MAIL_TO` | `contact@fun4brain.ch` | where contact form messages are delivered. The visitor's address is set as `Reply-To` |
| `FORM_SECRET` | random per process | key that signs the form's timestamp token. Set it if you run more than one instance; otherwise a restart only means forms open at that moment are shown again to re-send |

In production `BASE_URL` must be `https://fun4brain.ch` — the apex host over
https, which is what `wp_options.siteurl` was. Invalid values fail at startup
rather than producing broken canonical tags.

> `ENV=dev` reads from `./web`, so the process must run from the repository
> root. `ENV=prod` (the default) runs from anywhere.

---

## Layout

```
.
├── .ko.yaml                   ko image build settings (task image)
├── mise.toml                  pinned tools + env
├── Taskfile.yml               tasks (task --list)
├── mise.local.toml.example    template for your machine-local env
├── redirects.csv              every old URL: keep | 301 | 410, with reasons
├── embed.go                   embeds redirects.csv
├── cmd/web/main.go            config, wiring, graceful shutdown
├── internal/
│   ├── config/                ADDR, BASE_URL, ENV
│   ├── server/                router, middleware, handlers, SEO, redirects
│   └── templates/             parsing + FuncMap (icon, asset, year, buttonClass)
├── web/
│   ├── embed.go               //go:embed templates static icons
│   ├── templates/             layouts/ partials/ pages/
│   ├── static/                css/ fonts/ img/ favicon/
│   └── icons/                 vendored Lucide SVGs
└── scripts/                   one-off extraction + asset helpers
```

### How rendering works

Each page is parsed into **its own** template set — base layout + all partials
+ one page template — so two pages can both define a `main` block without
colliding. Pages render into a buffer first; the response is only written once
rendering succeeded, otherwise a clean 500 page is served.

Handlers receive a **typed struct**, never `map[string]any`. `PageData` carries
the fields every page needs; a page wanting more embeds it (see
`EselspielData`, `KontaktData` in `internal/server/pages.go`).

### Styling rules

- Tailwind v4, CSS-first. One entry file, `web/static/css/input.css`, with the
  design tokens in `@theme`. There is no `tailwind.config.js`.
- Reuse comes from **Go template partials**, not `@apply`. The exceptions are
  `.prose-legal`, for the legal pages, where the markup is one block of
  content with no per-element classes to attach, and the `.section-nav`
  scroll highlighting on the Eselspiel page.
- The visual design (colours, type, components) is documented in
  [`AGENTS.md`](AGENTS.md).
- **Class names are never built dynamically.** Variants map to complete, static
  class strings in `buttonClass()` in `internal/templates/templates.go`, which
  Tailwind scans via `@source`.
- Mobile-first: base styles, then `sm:` / `md:` / `lg:`.
- Accessibility: a skip link, visible `focus-visible:` rings, `motion-reduce:`
  on transitions, 44px minimum tap targets (`min-h-11`), one `<h1>` per page in
  correct order, and `aria-current="page"` on the active nav link. The mobile
  menu is `<details>`/`<summary>` and needs no JavaScript.

`app.css` is generated and gitignored. `task build`, `task test` and
`task image` all build it first.

---

## Security headers

Set by `securityHeaders` in `internal/server/middleware.go`:

- `Content-Security-Policy: default-src 'self'; script-src 'none'; style-src
  'self'; img-src 'self'; font-src 'self'; connect-src 'self'; form-action
  'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'`
  — `script-src 'none'`, not `'self'`: the site ships no JavaScript at all.
- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: strict-origin-when-cross-origin`
- `Permissions-Policy: geolocation=(), camera=(), microphone=(), payment=(), usb=()`
- `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin`

Responses are compressed with **gzip** (standard library; text content types
only). Server read/write/idle timeouts are set, and SIGINT/SIGTERM drains
connections with a 15s budget.

`http` → `https` redirection is **not** done by the app. The old site used the
`https-redirection` plugin; that belongs in your TLS terminator.

---

## Tests

```bash
task test
```

The suite enforces the URL contract, which is the point of the whole migration:

- every `keep` row in `redirects.csv` returns **200** at its exact path with
  the old site's `<title>`, `robots` meta and description
- every `301` row returns **301** with the expected `Location` (subtree rules
  are probed below their prefix)
- every `410` row returns **410**
- each page's canonical link equals **its own** URL
- unknown routes return **404**, and exact-match patterns do not match
  subtrees (`/eselspiel/unterseite/` is a 404, not the Eselspiel page)
- `sitemap.xml` lists every kept page with its `lastmod` and **no** removed URL
- every template parses, so a broken template fails `go test`
- no page loads an external subresource, contains a `<script>`, or embeds an
  iframe
- each page has exactly one `<h1>`

---

## Container image

Built with [ko](https://ko.build), no Dockerfile:

```bash
KO_DOCKER_REPO=registry.example/fun4brain task image   # build and push
KO_DOCKER_REPO=ko.local/fun4brain PLATFORMS=linux/arm64 task image   # load into local Docker
docker run --rm -p 8080:8080 \
  -e ADDR=0.0.0.0:8080 \
  -e BASE_URL=https://fun4brain.ch \
  ko.local/fun4brain
```

`task image` builds the stylesheet, then runs `ko build --image-user=1000`
with the build settings in `.ko.yaml` (`-trimpath`, `-s -w`, `CGO_ENABLED=0`).
The image is `distroless/static` running as uid 1000 (rootless) with the
single binary at `/ko-app/web` and nothing else. By default it is built for
`linux/amd64` and `linux/arm64`.

ko cannot set runtime environment variables, so the image uses the app's
defaults. **`ADDR` must be set to `0.0.0.0:8080`** (the default
`127.0.0.1:8080` is unreachable from outside the container), and `BASE_URL`
to `https://fun4brain.ch` in production.

### CI (`.github/workflows/ci.yml`)

Images are pushed to this repository's GitHub Container Registry package
(`ghcr.io/<owner>/<repo>`).

- **Pull requests:** `task test`, `cog check` on the PR's commits, and a
  pre-release image tagged `<current version>-<branch slug>.<run id>`.
- **main:** `task test`, then [cocogitto](https://docs.cocogitto.io) works out
  the next version from the conventional commits since the last `v*` tag
  (`1.0.0` if there is none yet; `scripts/ci-version.sh`). The image is pushed as `<version>` and `latest`,
  and the commit is tagged `v<version>` with a GitHub release. If only
  `docs:`/`chore:`/… commits landed, nothing is built or released.

Commit messages must follow [Conventional Commits](https://www.conventionalcommits.org)
(`feat:` → minor, `fix:` → patch, `!`/`BREAKING CHANGE` → major).

---

## Adding the shop later

Nothing shop-related is implemented — no database code, no sessions, no
placeholder routes. The structure leaves room for it:

- **`internal/shop/`** (to add) — catalogue, cart and order logic, as plain Go
  with no HTTP in it.
- **`internal/store/`** (to add) — persistence behind an interface, so handlers
  never touch SQL directly.
- **`internal/server/`** — handlers are already grouped per feature
  (`pages.go`, `handlers.go`, `seo.go`, `redirects.go`). A shop becomes its own
  file plus its own route group in `routes()`; the page table in `pages.go`
  stays untouched.

Decisions that will need making:

1. **Database.** SQLite (`modernc.org/sqlite`, cgo-free, keeps single-binary
   deployment) for one product and low volume; Postgres if you want managed
   backups and concurrent writers. SQLite is the better fit for this site.
2. **Sessions.** A signed cookie holding only a cart id is enough; no server
   state. `crypto/hmac` covers it without a dependency.
3. **CSRF.** The first `POST` on this site needs it. Go 1.25+ has
   `http.CrossOriginProtection`, which fits the stdlib-only constraint.
4. **Payment.** The old shop used the **zahls.ch** gateway plugin, and the AGB
   names Vorauskasse, Kreditkarte and **Twint** — so Twint support matters
   here. Stripe covers cards plus Twint in CHF. Never let price or stock come
   from the client; recompute both server-side.
5. **Stock.** `_manage_stock` was on, with `_stock = 0` and no backorders. That
   needs to move into the database rather than staying a constant in
   `handlers.go`.
6. **Legal.** The AGB and Datenschutzerklärung describe a shop that currently
   does not exist. Re-read [`NOTES.md` §2](NOTES.md) before reopening one: the
   cookie and analytics sections in particular will need to match reality
   again.

Re-adding a shop also means the `410` rows for `/warenkorb/`, `/kasse/` and
`/mein-konto/` in `redirects.csv` must become `keep`. The test suite will fail
until the table and the routes agree, which is intentional.

---

## Licenses

See [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md). The binary contains
no third-party Go code; `go.mod` has no `require` block.
