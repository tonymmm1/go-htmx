# Makefile – go-htmx stack

# PORT comes from the environment, then .env, then defaults to 8080
ENV_PORT   := $(shell sed -n 's/^PORT=//p' .env 2>/dev/null | tr -d "\"' ")
PORT       ?= $(or $(ENV_PORT),8080)
PROXY_PORT ?= 7331
PROXY_BIND ?= 127.0.0.1
# Docker names follow the module name, so each site gets its own.
APP_NAME   := $(notdir $(shell awk '$$1 == "module" { print $$2; exit }' go.mod))
IMAGE      ?= $(APP_NAME)
CONTAINER  ?= $(APP_NAME)-dev

STATICCHECK_VERSION ?= v0.8.2
GOVULNCHECK_VERSION ?= v1.9.0

GO_BUILD := CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"
# Directories holding Go code (avoids walking .tools and friends).
GO_DIRS  := cmd internal static templates scripts/setup

.DEFAULT_GOAL := help

# A positional generator name is data, even if it also names a Make target.
# Keep the regular rules out of this invocation (including clean and dev).
ifneq ($(filter new-page new-component,$(MAKECMDGOALS)),)
ifeq ($(filter new-page new-component,$(firstword $(MAKECMDGOALS))),)
$(error Invoke the generator on its own)
endif
ifneq ($(words $(MAKECMDGOALS)),1)
ifneq ($(words $(MAKECMDGOALS)),2)
$(error Expected a single generator name)
endif
ifdef NAME
$(error Pass either NAME or a positional name)
endif
override NAME := $(word 2,$(MAKECMDGOALS))
ifeq ($(filter new-page new-component,$(NAME)),)
.PHONY: $(NAME)
$(NAME): ;
else
$(error Use NAME for a generator name matching another generator)
endif
endif
export NAME NAV INDEX
.PHONY: new-page new-component
new-page:
	@bash scripts/new-page.sh "$$NAME"
new-component:
	@bash scripts/new-component.sh "$$NAME"
else

.PHONY: all help setup tools deps generate css dev watch-templ watch-css \
	build run test test-race test-generators check-docs fmt fmt-check vet lint check audit \
	docker-build docker-up docker-down compose-up compose-dev compose-down \
	clean clean-all strip-examples

all: dev

## Setup ---------------------------------------------------------------------

# One-command setup: fixes module paths, creates .env, installs deps, builds CSS
setup: export MODULE := $(MODULE)
setup:
	@bash setup.sh "$$MODULE"

# templ is pinned as a Go tool in go.mod; the Tailwind standalone CLI and the
# daisyUI plugin are downloaded into .tools/ with pinned checksums (no Node.js).
TAILWIND := .tools/tailwindcss
TAILWIND_ARGS := -i ./styles/input.css -o ./static/css/styles.css

tools:
	@bash scripts/install-tools.sh

deps: tools
	@go mod download

## Code generation -------------------------------------------------------------

generate:
	@go tool templ generate

css: tools
	@$(TAILWIND) $(TAILWIND_ARGS) --minify

## Development ------------------------------------------------------------------

# Hot reload: templ watches .templ and .go files, regenerates code, restarts the
# server (`go run`) on Go changes and reloads the browser through its proxy.
# Open http://localhost:$(PROXY_PORT) (the proxy) rather than :$(PORT).
# css runs first so the server never starts before static/css/styles.css exists
# (static.Path panics on missing assets in development).
dev: css
	@echo "Dev server: http://localhost:$(PROXY_PORT) (proxying :$(PORT))"
	@$(MAKE) --no-print-directory -j2 watch-templ watch-css

watch-templ:
	@APP_ENV=development PORT=$(PORT) go tool templ generate --watch \
		--cmd="go run ./cmd/server" \
		--proxy="http://localhost:$(PORT)" \
		--proxyport=$(PROXY_PORT) --proxybind=$(PROXY_BIND) \
		--open-browser=false

# --watch=always keeps watching when stdin is closed (make -j, docker compose)
watch-css: tools
	@$(TAILWIND) $(TAILWIND_ARGS) --watch=always

## Build ------------------------------------------------------------------------

build: css generate
	@$(GO_BUILD) -o bin/server ./cmd/server
	@echo "Build complete: ./bin/server"

run: build
	@APP_ENV=production ./bin/server

## Quality ----------------------------------------------------------------------

# Tests need the CSS because static/ embeds it
test: css generate
	@go test ./...

test-race: css generate
	@CGO_ENABLED=1 go test -race ./...

# The scaffolder removes itself. Downstream sites run their own generated Go tests.
test-generators: tools
ifneq ($(wildcard create-go-htmx.sh),)
	@bash scripts/test-generators.sh
endif

# Verify paths, links and make targets referenced in the agent docs exist
check-docs:
	@bash scripts/check-docs.sh

fmt:
	@gofmt -w $(GO_DIRS)
	@go tool templ fmt templates

fmt-check:
	@unformatted="$$(gofmt -l $(GO_DIRS))"; \
	if [ -n "$$unformatted" ]; then echo "Run 'make fmt'; unformatted Go files:"; echo "$$unformatted"; exit 1; fi
	@go tool templ fmt -fail templates

vet: generate
	@go vet ./...

lint: vet
	@go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...

# Everything CI runs except the dependency audit and the Docker build
check: fmt-check lint check-docs test-race test-generators build

# Scans the Go code that ships in the binary for known vulnerabilities
audit:
	@go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

## Docker -----------------------------------------------------------------------

docker-build:
	docker build -t $(IMAGE):latest .

docker-up: docker-build
	docker run -d --name $(CONTAINER) -p $(PORT):8080 $(IMAGE):latest
	@echo "Container $(CONTAINER) running on http://localhost:$(PORT)"

docker-down:
	docker stop $(CONTAINER) || true
	docker rm $(CONTAINER) || true

compose-up:
	docker compose up -d app
	@echo "Application running on http://localhost:$(PORT)"

compose-dev:
	docker compose --profile dev up dev

compose-down:
	docker compose --profile dev down

## Cleanup ----------------------------------------------------------------------

clean:
	@rm -rf bin/ tmp/ static/css/*
	@find templates -type f -name "*_templ.go" -delete
	@echo "Clean complete"

clean-all: clean
	@rm -rf .tools/
	@go clean -modcache
	@echo "Deep clean complete"

## Generators -------------------------------------------------------------------

# Remove the demo pages and the template's own docs from a new site
strip-examples:
	@bash scripts/strip-examples.sh

help:
	@echo "Go-HTMX Makefile Commands:"
	@echo ""
	@echo "Setup & Development:"
	@echo "  make setup [MODULE=path]  - Complete project setup (run this first!)"
	@echo "  make dev                  - Hot-reload dev server on http://localhost:$(PROXY_PORT)"
	@echo "  make build                - Build production binary (./bin/server)"
	@echo "  make run                  - Build and run the server (APP_ENV=production)"
	@echo "  make generate             - Generate Go code from .templ files"
	@echo "  make css                  - Build minified CSS"
	@echo ""
	@echo "Generators:"
	@echo "  make new-page NAME=pricing [NAV=true] [INDEX=false] - Page, route and test"
	@echo "  make new-component NAME=card - Generate a new component"
	@echo "  make strip-examples       - Remove the demo pages and template docs (new sites)"
	@echo ""
	@echo "Quality:"
	@echo "  make test                 - Run tests"
	@echo "  make test-race            - Run tests with the race detector"
	@echo "  make test-generators      - Smoke-test project generators"
	@echo "  make check-docs           - Check paths and targets referenced in AGENTS.md"
	@echo "  make fmt                  - Format Go and templ files"
	@echo "  make fmt-check            - Fail if Go or templ files need formatting"
	@echo "  make vet                  - go vet"
	@echo "  make lint                 - go vet + staticcheck"
	@echo "  make check                - Format check, lint, tests, build (CI)"
	@echo "  make audit                - govulncheck"
	@echo ""
	@echo "Docker:"
	@echo "  make docker-build         - Build Docker image"
	@echo "  make docker-up            - Build and run Docker container"
	@echo "  make docker-down          - Stop and remove Docker container"
	@echo "  make compose-up           - Start with docker compose (production)"
	@echo "  make compose-dev          - Start with docker compose (dev mode)"
	@echo "  make compose-down         - Stop docker compose services"
	@echo ""
	@echo "Maintenance:"
	@echo "  make deps                 - Download Go modules and CSS tools"
	@echo "  make tools                - Download Tailwind CLI + daisyUI into .tools/"
	@echo "  make clean                - Clean build artifacts"
	@echo "  make clean-all            - Also remove .tools/ and the Go module cache"
endif
