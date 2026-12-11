# Quick Start

You need Go 1.27.5 or later, Git, make and curl. There's no Node.js or npm: the CSS is built with the Tailwind standalone
CLI, which setup downloads into `.tools/`.

## 1. Create a project

Pick one of these. Each ends with a project that has your module path, a `.env`, installed dependencies,
generated templ code and built CSS.

### Option A: scaffolder

```bash
curl -fsSL https://raw.githubusercontent.com/tonymmm1/go-htmx/main/create-go-htmx.sh \
  | bash -s -- my-project github.com/you/my-project --clean --name "My Website" --url https://example.org
cd my-project
```

With `--clean`, you get a minimal homepage and About page, a project README and no demos.
Omit `--clean` to explore the examples. Both modes support `--name` and `--url`. The URL should contain
only a scheme, host and optional port. The initial commit requires a configured Git identity.

When running the script from a template checkout, add `--local` to use that working tree,
including non-ignored source files, in place of the public default branch.

Or download `create-go-htmx.sh` and run `bash create-go-htmx.sh my-project`. It prompts for the module
path (default `github.com/<your user>/my-project`). The script clones the template into `my-project/`,
removes its git history, runs `setup.sh` with your module path, and makes an initial git commit.

### Option B: clone or GitHub template

Clone the repository (or create a new repository from it on GitHub and clone that), then run setup with
your module path:

```bash
git clone https://github.com/tonymmm1/go-htmx.git my-project
cd my-project
bash setup.sh github.com/you/my-project
```

`setup.sh` updates `go.mod` and local imports in `.go` and `.templ` files. Generators read the current module from `go.mod`.
`make setup MODULE=github.com/you/my-project` does the same; plain `make setup` keeps the current module path.

### Option C: gonew

```bash
go run golang.org/x/tools/cmd/gonew@latest github.com/tonymmm1/go-htmx github.com/you/my-project
cd my-project
make setup
git init
```

`gonew` rewrites imports in `.go` files only; `make setup` fixes the ones in `.templ` files.

## 2. Run it

```bash
make dev
```

Open **http://localhost:7331** (templ's live-reload proxy; the app itself listens on port 8080). Edit
`templates/pages/index.templ` and the browser reloads. Go changes restart the server.
Sites created with demos have an `/examples` page.

## 3. First changes

**Add a page:**

```bash
make new-page NAME=pricing NAV=true
```

This creates `templates/pages/pricing.templ` and adds a `GET /pricing` route and `HandlePricing` handler
to `internal/pages/pages.go`, along with a sitemap entry and a handler test in
`internal/pages/pricing_page_test.go`. `NAV=true` adds a header link. Use `INDEX=false` to omit
the sitemap entry and add a `noindex` tag. Run `make generate` if the dev server isn't running.

**Add a component:**

```bash
make new-component NAME=pricing-card
```

Then import `github.com/you/my-project/templates/components` in a page and use
`@components.PricingCard("Pro")`.

**Return a fragment for htmx.** Add a route in `internal/pages/pages.go` and render a component with
`Render`. Use `RenderPage` for full pages. The [fragment recipe](docs/agents/recipes.md#add-an-htmx-fragment-endpoint)
includes a component, handler and button that work in a clean project.

**Make it your site** by running `make strip-examples` if you kept the demos,
then set the name, production URL, footer and other per-site values in `internal/site/site.go`.

**Change themes or add CSS:** edit `styles/input.css`.

**Add JavaScript:** put it in `static/js/app.js`. The Content Security Policy blocks inline `<script>`,
`style="..."` and `hx-on:*` attributes.

**Add a new asset directory** (e.g. `static/fonts/`): add it to the `//go:embed` line in
`static/static.go`, or it won't be in the production binary.

## 4. Before you commit

```bash
make check   # format check, go vet + staticcheck, race tests, generator test, build
```

## 5. Deploy

```bash
make build && ./bin/server   # single binary, assets embedded
make docker-up               # or a ~20 MB distroless image
```

The app runs in production mode unless `APP_ENV=development` is set; note that `./bin/server` also loads
`.env` from the current directory if there is one. If it runs behind a reverse proxy, set
`TRUSTED_PROXIES` to the proxy's network so rate limiting sees real client IPs, and set HSTS on the proxy.
See the [README](README.md) for configuration, middleware and deployment details.

## Troubleshooting

- **`templ: command not found`**: templ is a Go tool in this project. Use `go tool templ generate` or
  `make generate`.
- **500 error mentioning `has the asset been built?`**: the CSS is missing. Run `make css`.
- **Port in use**: set `PORT` in `.env`, or run `PROXY_PORT=7332 make dev` for the proxy port.
