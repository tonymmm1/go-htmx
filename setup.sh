#!/usr/bin/env bash

# Setup script for the go-htmx template.
#
# Usage: bash setup.sh [module-path]
#
# Safe to re-run. It:
#   1. checks prerequisites (Go version from go.mod, make, curl),
#   2. optionally sets the module path in go.mod, then rewrites any remaining
#      template import paths in .go/.templ files (also fixes up projects created
#      with `gonew`, which only rewrites .go files),
#   3. creates .env from .env.example,
#   4. installs dependencies, generates templ code, builds CSS and compiles.

set -euo pipefail

GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

readonly NEW_MODULE="${1:-}"
if (( $# )); then shift; fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

step() { echo -e "\n${BLUE}$*${NC}"; }
ok() { echo -e "${GREEN}✓ $*${NC}"; }
fail() { echo -e "${RED}✗ $*${NC}" >&2; exit 1; }

echo -e "${BLUE}"
cat << "EOF"
   ____          _   _ _____ __  ____  __
  / ___| ___    | | | |_   _|  \/  \ \/ /
 | |  _ / _ \   | |_| | | | | |\/| |\  /
 | |_| | (_) |  |  _  | | | | |  | |/  \
  \____|\___/___|_| |_| |_| |_|  |_/_/\_\
           |_____|

Go + HTMX + Templ + Tailwind CSS Starter
EOF
echo -e "${NC}"

# --- Prerequisites ----------------------------------------------------------
step "Checking prerequisites..."

REQUIRED_GO=$(awk '$1 == "go" { print $2; exit }' go.mod)
command -v go &> /dev/null || fail "Go is not installed. Please install Go $REQUIRED_GO or later."
# Let Go select the toolchain and enforce the complete version in go.mod.
OLD_MODULE=$(go list -m -f '{{.Path}}') || fail "Could not load go.mod. This project requires Go $REQUIRED_GO or later."
ok "$(go env GOVERSION)"

command -v curl &> /dev/null || fail "curl is not installed (needed to download the Tailwind CLI)."
ok "curl"

command -v make &> /dev/null || fail "make is not installed."
ok "make"

# --- Module path ------------------------------------------------------------
step "Checking module path..."

CURRENT_MODULE="${NEW_MODULE:-$OLD_MODULE}"
[[ "$CURRENT_MODULE" =~ ^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$ ]] || fail "Invalid module path: $CURRENT_MODULE"

# Validate the new path before changing files. Keep the old path available for
# repeat renames and let the helper repair .templ imports left behind by gonew.
go mod edit -module "$CURRENT_MODULE" -print > /dev/null
go run -buildvcs=false ./scripts/setup -from "$OLD_MODULE" -to "$CURRENT_MODULE" "$@"
if [[ "$OLD_MODULE" != "$CURRENT_MODULE" ]]; then
    go mod edit -module "$CURRENT_MODULE"
fi
ok "Module is $CURRENT_MODULE"

# --- Environment ------------------------------------------------------------
step "Checking .env..."
if [[ -f .env ]]; then
    echo -e "${YELLOW}⚠ .env already exists, leaving it alone${NC}"
else
    cp .env.example .env
    ok ".env created from .env.example"
fi

# --- Dependencies, code generation, CSS ------------------------------------
step "Installing dependencies..."
make --no-print-directory deps
ok "Go modules and CSS tools (Tailwind CLI, daisyUI) installed"

step "Generating templ code and CSS..."
# A new module path can change how imports sort, so reformat before generating.
make --no-print-directory fmt generate css
ok "Templ code and CSS generated"

step "Compiling..."
go build ./...
ok "Project compiles"

echo ""
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo -e "${GREEN}✓ Setup complete! Your project is ready.${NC}"
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo ""
echo -e "${BLUE}Start the development server (hot reload):${NC}"
echo -e "  ${YELLOW}make dev${NC}   then open ${GREEN}http://localhost:7331${NC}"
echo ""
echo -e "${BLUE}Other useful commands:${NC}"
echo -e "  ${YELLOW}make build${NC}       - Build for production"
echo -e "  ${YELLOW}make check${NC}       - Format check, lint, tests (what CI runs)"
echo -e "  ${YELLOW}make docker-up${NC}   - Run in Docker"
echo -e "  ${YELLOW}make help${NC}        - Show all commands"
echo ""
