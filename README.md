# Go-HTMX Starter Template

[![CI](https://github.com/tonymmm1/go-htmx/actions/workflows/ci.yml/badge.svg)](https://github.com/tonymmm1/go-htmx/actions/workflows/ci.yml)

A small, production-minded starter for server-rendered websites with Go, [htmx](https://htmx.org/),
[templ](https://templ.guide/), [Tailwind CSS](https://tailwindcss.com/) 4 and [daisyUI](https://daisyui.com/) 5.
It uses the standard library for routing and middleware, builds into one static binary with all assets
embedded, and needs no Node.js: CSS is built with the Tailwind standalone CLI.

[Quick start guide](QUICKSTART.md) · [UI components (daisyUI, shadcn-style)](docs/ui.md) · [Comparison with other approaches](COMPARISON.md) · [Agent instructions](AGENTS.md)

## Why it's lightweight

- **The whole home page is about 28 KB with Brotli** (31 KB gzipped), including the stylesheet (~12 KB),
  htmx (~12 KB) and the app script (~2 KB). No client framework and no CDN: htmx 4.0.2 is vendored in
  `static/js/`.
- **A ~9 MB static binary** (`CGO_ENABLED=0`, stripped) contains the server, the compiled templates and
  every static asset.
- **A ~20 MB container image**: `gcr.io/distroless/static-debian12:nonroot` plus the binary, nothing else.
- **Assets are cached forever and served precompressed.** URLs carry a content hash
  (`/static/css/styles.css?v=<hash>`), are served `immutable` for a year, and are compressed once at
  startup with Brotli and gzip; each client gets the best encoding it accepts.
- **Three direct Go dependencies**: templ, godotenv and [brotli](https://github.com/andybalholm/brotli)
  (pure Go, used to precompress assets). Everything else is the standard library.

## What's included

- `net/http` routing (Go 1.22+ patterns), graceful shutdown, server timeouts, HTTP/1.1 + h2c, `GET /healthz`
- Middleware: structured request logging (`log/slog`), panic recovery, security headers with a strict
  Content Security Policy, CSRF protection, per-IP rate limiting, gzip
- Page rendering that serves full documents to normal navigation, boosted links, history restores and
  `hx-select`, and just the page content to targeted htmx requests (`HX-Request-Type: partial`)
- `hx-boost` navigation with a progress bar, a light/dark theme toggle, error toasts for failed htmx
  requests, and styled 404 and 500 pages
- `/robots.txt`, `/sitemap.xml`, canonical links and Open Graph tags
- One file of per-site settings (`internal/site/site.go`) and `make strip-examples` to remove the demo
- Working htmx examples at `/examples` (fragment GET, debounced search, form POST)
- Page and component generators, hot reload via templ's watcher, Docker and GitHub Actions CI

## Quick start

You need Go 1.27.5 or later, Git, make and curl. The scaffolder creates an initial commit using your Git identity.
With `GOTOOLCHAIN=auto`, Go downloads the toolchain required by `go.mod` if your installed version is older.

For a new site with a minimal home page, About page and project README, run

```bash
curl -fsSL https://raw.githubusercontent.com/tonymmm1/go-htmx/main/create-go-htmx.sh \
  | bash -s -- my-project github.com/you/my-project --clean --name "My Website" --url https://example.org
cd my-project
make dev
```

Omit `--clean` to keep the demos. The name defaults to the project directory in clean mode.
The optional URL is an HTTP(S) origin. Leave it out until you have a production domain.
By default the script clones the public repository's default branch. Set `GO_HTMX_TEMPLATE_REPO`
to use another Git repository. For a local checkout, run the script from the parent directory
where you want to create the new site. The `--local` option includes uncommitted edits and
non-ignored new files in template source directories. Review those files before sharing the project.

```bash
bash go-htmx/create-go-htmx.sh my-project example.org/my-project --local --clean
```

To start from a clone and keep the template history, run

```bash
git clone https://github.com/tonymmm1/go-htmx.git my-project
cd my-project
make setup MODULE=github.com/you/my-project   # omit MODULE to keep the module path
make dev
```

Open **http://localhost:7331**. That is templ's live-reload proxy in front of the app, which listens on
`PORT` (8080). `/examples` shows the htmx demos.

`setup.sh` checks prerequisites, sets the module path and rewrites imports in `.go` and `.templ` files,
copies `.env.example` to `.env`, downloads Go modules and the CSS tools, generates templ code, builds the CSS and
compiles. It is safe to re-run. To start a project with the scaffolder or `gonew`, see
[QUICKSTART.md](QUICKSTART.md).

### The dev loop

`make dev` runs two watchers in parallel:

- `go tool templ generate --watch`: regenerates Go code from `.templ` files, restarts the server
  (`go run ./cmd/server`) when Go code changes and reloads the browser through the proxy.
- Tailwind's watcher: rebuilds `static/css/styles.css` from `styles/input.css` and the classes it finds in
  `templates/`, `internal/` and `static/js/app.js`.

In development (`APP_ENV=development`) static files are read from disk with `Cache-Control: no-cache`, so
CSS changes show up on the next page load without a restart. templ is pinned as a Go tool in `go.mod`, so
there is nothing to install globally: run it as `go tool templ`.

## Project structure

```
cmd/server/main.go        Entry point: config, logger, signals, -healthcheck flag
internal/
  config/                 PORT, APP_ENV, TRUSTED_PROXIES (+ optional .env)
  site/site.go            Per-site values: name, URL, language, footer, rate limit, extra CSP sources
  server/                 Routes, middleware stack, timeouts, graceful shutdown, /healthz
  middleware/             Logging, recovery, security headers, rate limit, gzip
  contentcoding/          Accept-Encoding negotiation (shared by gzip middleware and static)
  pages/
    pages.go              Routes, sitemap paths and page handlers
    examples.go           The /examples demo (removed by make strip-examples)
    seo.go                /robots.txt, /sitemap.xml, /favicon.ico
    render.go             RenderPage, Render, RenderError, IsHTMX, IsBoosted, IsPartial
templates/
  layouts/layout.templ    Document shell, nav, theme toggle, toasts
  layouts/meta.go         layouts.Meta (title, description, canonical URL, preview image)
  pages/*.templ           Pages (index, about, examples, not-found, error)
  components/*.templ      Reusable components and htmx fragments
static/
  static.go               Embeds and serves assets (go:embed, hashing, Brotli/gzip, ETags)
  css/                    Tailwind output (generated, gitignored)
  js/app.js               Theme toggle and htmx error toasts
  js/htmx.min.js          Vendored htmx 4.0.2
  img/favicon.svg
styles/input.css          Tailwind entry point (daisyUI themes, custom CSS)
.tools/                   Tailwind standalone CLI + daisyUI bundle (downloaded, gitignored)
scripts/                  install-tools.sh, new-page.sh, new-component.sh, strip-examples.sh,
                          test-generators.sh, check-docs.sh
scripts/setup/            Go import rewriting and site branding
setup.sh                  Project setup and module rename
create-go-htmx.sh         Scaffolder: clone, setup, git init
docs/ui.md                UI library guide (daisyUI, shadcn-style alternatives)
docs/agents/              Architecture notes and task recipes for coding agents
AGENTS.md                 Instructions for coding agents (CLAUDE.md imports it)
```

## Adding pages and fragments

### Pages

```bash
make new-page NAME=contact-us NAV=true
make new-page NAME=thank-you INDEX=false
```

The first command creates `templates/pages/contact-us.templ` and `internal/pages/contact-us_page_test.go`,
registers `GET /contact-us` and `HandleContactUs`, and adds the page to the sitemap and navigation.
`NAV` defaults to `false` and `INDEX` defaults to `true`. Setting `INDEX=false` omits the sitemap
entry and adds a `noindex` robots tag. The page stays publicly accessible. The positional form `make new-page contact-us`
also works. Run `make generate` or leave `make dev` running.

By hand, a page is a templ component wrapped in `layouts.Layout`:

```templ
templ About() {
	@layouts.Layout(layouts.Meta{
		Title:       "About",
		Description: "What is included in the Go-HTMX starter template.",
		Path:        "/about",
	}) {
		<div class="container mx-auto px-4 py-8">...</div>
	}
}
```

`Title` renders as `About · Go-HTMX` (leave it empty for just the site name, `Name` in
`internal/site/site.go`), `Description` becomes `<meta name="description">` and `og:description`, and
`Path` marks the matching nav link as current and forms the canonical URL. `Image` (optional) is the
link-preview image.

The handler and route:

```go
mux.HandleFunc("GET /about", h.HandleAbout)

func (h *Handler) HandleAbout(w http.ResponseWriter, r *http.Request) {
	RenderPage(w, r, http.StatusOK, pagetemplates.About())
}
```

`RenderPage(w, r, status, page)` decides how much of the page to send:

| Request | Response |
|---------|----------|
| Normal navigation, boosted link or form (`hx-boost`), history restore, `hx-select` | Full document |
| htmx request that targets part of the page, e.g. `hx-get="/about" hx-target="#panel"` | Page content only, no `<html>`, nav or footer |

htmx 4 sends `HX-Request-Type: partial` for the second kind and `full` for the first; `RenderPage` keys on
that header and sets `Vary: HX-Request, HX-Request-Type` so caches keep the two apart. Unknown
paths fall through to the `GET /` catch-all, which renders the 404 page with `RenderPage`.

### Fragments

Endpoints that htmx swaps into an existing page return a component with `Render`:

```go
// HandleExampleTime returns only the fragment HTMX swaps into the page.
func (h *Handler) HandleExampleTime(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := time.Now().Format("Mon, 02 Jan 2006 15:04:05 MST")
	Render(w, r, http.StatusOK, components.ServerTime(now))
}
```

Both functions render into a pooled buffer first, so a template error becomes a clean 500 instead of a
half-written page. `pages.IsHTMX(r)`, `pages.IsBoosted(r)` and `pages.IsPartial(r)` are available if a handler
needs to branch on the request type itself.

### Components

```bash
make new-component NAME=feature-card   # templates/components/feature-card.templ
```

Use it from a page with `@components.FeatureCard("Title")` after importing
`<your module>/templates/components`.

### Frontend rules (CSP)

The Content Security Policy only allows same-origin scripts and styles, so templates must not use inline
`<script>`, `style="..."` or `hx-on:*` attributes. The CSP has no `'unsafe-eval'`, so htmx features that
compile JavaScript at runtime (`hx-on:*`, `hx-vals="js:..."`, event filters like
`hx-trigger="click[ctrlKey]"`) don't work either. Put behaviour in
`static/js/app.js` (or a new file under `static/js/`) as event listeners on `document`, the way the theme
toggle and error toasts are written.

`app.js` shows a toast when an htmx request fails (4xx/5xx, network error, timeout) and keeps the error
body out of the page; htmx 4 would otherwise swap it in. Boosted navigation that returns an HTML error page,
such as the 404, is swapped in like a normal page load instead. An element with an `hx-status:<code>`
attribute (for example `hx-status:422="target:#errors"`) handles its own error responses.

### htmx 4

The vendored htmx is 4.x. If you're used to htmx 2, the differences that matter here are explicit
inheritance (`hx-boost:inherited` on `<body>`), new event names (`htmx:after:process`,
`htmx:response:error`, `htmx:error`), and error responses swapping by default. The
[htmx 4 changes](https://four.htmx.org/docs/whats-new-in-htmx-4) list everything; `AGENTS.md` has the short
version.

### Static assets

Reference assets with `static.Path`, which adds the content hash in production:

```templ
<link rel="stylesheet" href={ static.Path("css/styles.css") }/>
```

Only directories listed in the `//go:embed all:css img js` line in `static/static.go` are embedded. Add new
directories (fonts, etc.) there, or they will 404 in production. In development `static.Path` panics if the
file doesn't exist and logs a warning if it isn't embedded. Dotfiles and `.go` files are never served.

In production every compressible asset is compressed once at startup with Brotli (quality 11) and gzip
(level 9), keeping each variant only if it is smaller than the original. Clients get Brotli if they accept
it, otherwise gzip, otherwise the original bytes (`Accept-Encoding` q-values are honored), with
`Vary: Accept-Encoding` and a per-variant ETag. Range requests are served from the original bytes.
Brotli at quality 11 adds about 0.2 seconds to startup for the default assets (files are compressed in
parallel, once per process); the startup log
line reports the time and the total sizes. In development assets are read from disk and not precompressed
(the gzip middleware still compresses text responses).

### Styling

Themes are configured in `styles/input.css` (`light --default, dark --prefersdark`). With no saved
choice the site follows the OS preference; the toggle switches between light and dark and stores the
choice in `localStorage`. Custom CSS goes at the end of `styles/input.css`.

The CSS toolchain needs no Node.js. `make tools` (run automatically by `make css`, `make dev` and
`make setup`) downloads the [Tailwind CSS standalone CLI](https://tailwindcss.com/blog/standalone-cli),
which has the typography plugin built in, and daisyUI's standalone plugin bundle into `.tools/`. Both are
pinned to versions and SHA-256 checksums in `scripts/install-tools.sh`; to upgrade, change the versions
and checksums there.

[docs/ui.md](docs/ui.md) covers daisyUI conventions and how to switch to a shadcn/ui-style kit
([Basecoat](https://github.com/hunvreus/basecoat) or [shadcn-templ](https://templui.io/)) within the CSP.

## Starting a site from the template

If you kept the demo, follow these steps after `make setup`. Clean sites can go straight to step 2.

1. `make strip-examples` removes the `/examples` demo (handlers, templates, tests, links) and the
   template's own `README.md`, `QUICKSTART.md` and `COMPARISON.md`, leaving a short README for your project.
2. Edit `internal/site/site.go`:

| Value | Purpose |
|-------|---------|
| `Name`, `Lang`, `Footer` | Brand in the nav and page titles, `<html lang>`, footer text |
| `URL` | Production origin (`https://example.com`). Enables canonical links, `og:url`, `og:image` and `/sitemap.xml`; while empty they are left out |
| `Image` | Default link-preview image, an asset name under `static/` |
| `ThemeColorLight`, `ThemeColorDark` | Browser UI colour per colour scheme |
| `RateLimit`, `RateWindow` | Requests per client IP per window (default 100 per minute) |
| `CSP` | Extra Content Security Policy sources per directive, for analytics, embeds or an image host |

`/sitemap.xml` lists `sitemapPaths` in `internal/pages/pages.go` (`make new-page` adds to it by default), and
`/robots.txt` allows all crawlers and points at the sitemap. Docker image and container names follow the
module name.

## Configuration

Settings come from environment variables. `.env` (created from `.env.example` by setup) is loaded if
present; real environment variables take precedence.

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | Port the HTTP server listens on |
| `APP_ENV` | `production` | `development` serves static files from disk and logs text at debug level; `production` serves embedded assets and logs JSON. Any other value is an error. |
| `TRUSTED_PROXIES` | (empty) | Comma-separated CIDRs or IPs of reverse proxies whose `X-Forwarded-For` is trusted for the client IP (rate limiting and logs). Empty means the TCP peer address is always used. |

`.env.example` sets `APP_ENV=development`, so a local `.env` runs in development mode. The Makefile reads
`PORT` from `.env` too, and `make dev` accepts `PROXY_PORT` (default 7331) and `PROXY_BIND` (default
`127.0.0.1`).

## Security and performance notes

The middleware stack (`internal/middleware`), outermost first:

1. **Request logging**: one `slog` line per request with method, path, status, bytes, `duration_ms` and
   client IP. `/healthz` is logged at debug level.
2. **Panic recovery**: logs the stack and returns the styled 500 page, or aborts the connection if headers
   were already sent.
3. **Security headers**: CSP (above), `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`,
   `Referrer-Policy`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`. HSTS is not set; configure it on
   the TLS-terminating proxy.
4. **`CONNECT` and `TRACE` are rejected** with 405.
5. **Rate limiting**: 100 requests per minute per client IP (IPv6 grouped by /64), with `X-RateLimit-*`
   and `Retry-After` headers. `/static/` and `/healthz` are exempt. Change `RateLimit` and `RateWindow`
   in `internal/site/site.go`. Behind a proxy, set `TRUSTED_PROXIES` or every visitor shares
   the proxy's limit.
6. **CSRF protection**: `http.CrossOriginProtection` rejects cross-origin `POST`/`PUT`/`PATCH`/`DELETE`
   from browsers using `Sec-Fetch-Site` and `Origin`. No tokens needed.
7. **gzip** for text, JSON, JavaScript, XML and SVG responses. Static assets, `text/event-stream` and any
   response that already sets an `ETag` or `Content-Encoding` pass through untouched (a handler with an
   ETag manages its own representations). Dynamic responses are not Brotli-compressed:
   Brotli's high levels are too slow per request.

The server sets read-header (5s), read (15s), write (30s) and idle (120s) timeouts, caps headers at 64 KB
and gives in-flight requests 5s to finish on `SIGINT`/`SIGTERM`. Streaming handlers (SSE) must extend the
write deadline per request, for example:

```go
_ = http.NewResponseController(w).SetWriteDeadline(time.Time{}) // no deadline for this response
```

The server speaks HTTP/1.1 and HTTP/2 over cleartext (h2c), so a TLS-terminating proxy can use HTTP/2 to
reach it.

## Deployment

### Binary

```bash
make build                       # ./bin/server, assets embedded
APP_ENV=production ./bin/server  # production is also the default when APP_ENV is unset
```

Note that `./bin/server` loads `.env` from the working directory if it exists, so a local `.env` with
`APP_ENV=development` applies here too.

### Docker

The multi-stage `Dockerfile` builds the CSS with the Tailwind standalone CLI, compiles the binary with Go and copies only the
binary into `gcr.io/distroless/static-debian12:nonroot`. It runs as a non-root user and has a
`HEALTHCHECK` that runs `/app/server -healthcheck` (distroless has no shell or curl).

```bash
make docker-up      # build the image and run it on http://localhost:$PORT
make docker-down

make compose-up     # docker compose: read-only filesystem, all capabilities dropped, healthcheck
make compose-dev    # hot reload in a container; open http://localhost:7331
make compose-down
```

`server -healthcheck` requests `GET /healthz` on `127.0.0.1:$PORT` and exits 0 on 200, so orchestrators
can use the binary itself as the probe.

## Make targets

Run `make` (or `make help`) for the list.

| Target | Description |
|--------|-------------|
| `setup` | Run `setup.sh` (keeps the current module path; use `bash setup.sh <module>` to rename) |
| `dev` | templ watcher + Tailwind watcher, http://localhost:7331 |
| `build` / `run` | Build `./bin/server` (CSS, templ, static binary) / build and run it |
| `generate` / `css` | `go tool templ generate` / minified Tailwind build |
| `new-page NAME=pricing` / `new-component NAME=card` | Generate a page with a test (optional `NAV=true`, `INDEX=false`) or a component |
| `strip-examples` | Remove the demo pages and the template's own docs from a new site |
| `test` / `test-race` | `go test ./...` / with the race detector |
| `test-generators` | In the template, create demo and clean sites locally, rename modules, exercise cleanup and generators, then run the sites' own checks. Skipped when the scaffolder has been removed. |
| `check-docs` | Fail if `AGENTS.md`, `docs/ui.md` or `docs/agents/` reference missing files, links or make targets |
| `fmt` / `fmt-check` | Format Go and templ files / fail if anything is unformatted |
| `vet` / `lint` | `go vet` / `go vet` + staticcheck |
| `check` | `fmt-check`, `lint`, `check-docs`, `test-race`, `test-generators`, `build` |
| `audit` | govulncheck on the Go code |
| `deps` / `tools` | Download Go modules and CSS tools / download the CSS tools into `.tools/` |
| `docker-build` / `docker-up` / `docker-down` | Standalone image and container |
| `compose-up` / `compose-dev` / `compose-down` | Docker Compose app, dev profile, stop |
| `clean` / `clean-all` | Remove build output and generated files / also `.tools/` and the Go module cache |

CI (`.github/workflows/ci.yml`) runs `go mod verify`, `fmt-check`, `lint`, `check-docs`, `test-race`,
`test-generators`, `build` and `audit`, then builds the Docker image and smoke-tests it: `/healthz`, the
home page, the embedded stylesheet, and `server -healthcheck`. Dependabot (`.github/dependabot.yml`) opens
weekly update PRs for Go modules and GitHub Actions; the Tailwind CLI, daisyUI and htmx are pinned by hand
(see `scripts/install-tools.sh` and `static/static.go`).

## Troubleshooting

- **`templ: command not found`**: use `go tool templ ...` or `make generate`; templ isn't installed globally.
- **Panic `static.Path("css/styles.css") ... has the asset been built?`**: run `make css` (or `make dev`).
- **Port already in use**: change `PORT` in `.env`, or `PROXY_PORT=7332 make dev` for the proxy.

## License

[MIT](LICENSE)
