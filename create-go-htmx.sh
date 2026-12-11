#!/bin/bash

# create-go-htmx: Scaffold a new go-htmx project
# Usage: bash create-go-htmx.sh [project-name] [module-path] [--local] [--clean] [--name NAME] [--url ORIGIN]
# Or: curl -sSL <url> | bash -s -- my-project github.com/you/my-project
# Or (gonew): go run golang.org/x/tools/cmd/gonew@latest github.com/tonymmm1/go-htmx example.com/you/app
#             then run `make setup` inside the new directory.

set -eo pipefail

GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

TEMPLATE_REPO="${GO_HTMX_TEMPLATE_REPO:-https://github.com/tonymmm1/go-htmx.git}"

usage() {
    echo "Usage: bash create-go-htmx.sh [project-name] [module-path] [--local] [--clean] [--name NAME] [--url ORIGIN]"
}

CLEAN=false
LOCAL=false
SITE_NAME=""
SITE_URL=""
args=()
while (( $# )); do
    case "$1" in
        --clean) CLEAN=true ;;
        --local) LOCAL=true ;;
        --name|--url)
            if [[ -z "${2:-}" || "$2" == --* ]]; then usage >&2; exit 1; fi
            if [[ "$1" == --name ]]; then SITE_NAME="$2"; else SITE_URL="$2"; fi
            shift ;;
        --help|-h) usage; exit 0 ;;
        -*) usage >&2; exit 1 ;;
        *) args+=("$1") ;;
    esac
    shift
done
set -- "${args[@]}"
if (( $# > 2 )) || { (( $# == 0 )) && [[ ! -t 0 ]]; }; then usage >&2; exit 1; fi

# Banner
echo -e "${BLUE}"
cat << "EOF"
   ____          _   _ _____ __  ____  __
  / ___| ___    | | | |_   _|  \/  \ \/ /
 | |  _ / _ \   | |_| | | | | |\/| |\  / 
 | |_| | (_) |  |  _  | | | | |  | |/  \ 
  \____|\___/___|_| |_| |_| |_|  |_/_/\_\
           |_____|                        

Project Scaffolder
EOF
echo -e "${NC}"

# Get project name
if [ -z "$1" ]; then
    echo -e "${YELLOW}Enter project name:${NC}"
    read -r PROJECT_NAME
else
    PROJECT_NAME="$1"
fi

if [ -z "$PROJECT_NAME" ]; then
    echo -e "${RED}Error: Project name cannot be empty${NC}"
    exit 1
fi

# Validate project name
if [[ ! "$PROJECT_NAME" =~ ^[a-zA-Z0-9_][a-zA-Z0-9_-]*$ ]]; then
    echo -e "${RED}Error: Project name can only contain letters, numbers, hyphens, and underscores${NC}"
    exit 1
fi

# Check if directory exists
if [ -d "$PROJECT_NAME" ]; then
    echo -e "${RED}Error: Directory '$PROJECT_NAME' already exists${NC}"
    exit 1
fi

# Get module path. A piped script cannot safely prompt on standard input, so it
# accepts the module as its second argument and otherwise uses a sensible default.
if [ -n "${2:-}" ]; then
    MODULE_PATH="$2"
elif [ -t 0 ]; then
    echo -e "${YELLOW}Enter Go module path (e.g., github.com/username/$PROJECT_NAME):${NC}"
    read -r MODULE_PATH
else
    MODULE_PATH=""
fi

if [ -z "$MODULE_PATH" ]; then
    MODULE_PATH="github.com/$(whoami)/$PROJECT_NAME"
    echo -e "${BLUE}Using default: $MODULE_PATH${NC}"
fi

command -v git &> /dev/null || { echo -e "${RED}Error: git is not installed${NC}"; exit 1; }

# A local run uses the checkout containing this script, including edits that
# haven't been committed. Keep the source list narrow and respect .gitignore.
if [[ "$LOCAL" == true ]]; then
    source_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
    [[ -f "$source_dir/scripts/setup/main.go" ]] || { echo "--local needs a template checkout" >&2; exit 1; }
    export GO_HTMX_TOOLS_CACHE="${GO_HTMX_TOOLS_CACHE:-$source_dir/.tools}"
    target="$PWD/$PROJECT_NAME"
    mkdir -- "$target"
    (
        cd "$source_dir"
        git ls-files -z --cached --others --exclude-standard -- \
            .dockerignore .env.example .github .gitignore AGENTS.md CLAUDE.md COMPARISON.md \
            Dockerfile LICENSE Makefile QUICKSTART.md README.md cmd docker-compose.yml docs \
            go.mod go.sum internal scripts setup.sh static styles templates |
        while IFS= read -r -d '' file; do
            [[ -f "$file" ]] || continue
            mkdir -p -- "$target/$(dirname -- "$file")"
            cp -P -- "$file" "$target/$file"
        done
    )
else
    echo -e "${BLUE}📦 Cloning template...${NC}"
    git clone --depth 1 -- "$TEMPLATE_REPO" "$PROJECT_NAME"
    rm -rf -- "$PROJECT_NAME/.git"
fi
cd "$PROJECT_NAME"
rm -f create-go-htmx.sh
git init -q
if [[ "$CLEAN" == true ]]; then
    SITE_NAME="${SITE_NAME:-$PROJECT_NAME}"
    bash scripts/strip-examples.sh --clean "$SITE_NAME"
fi

# setup.sh renames the module, creates .env, installs dependencies and builds
echo ""
echo -e "${BLUE}🚀 Running setup (module: $MODULE_PATH)...${NC}"
bash setup.sh "$MODULE_PATH" --name "$SITE_NAME" --url "$SITE_URL" < /dev/null

# Generated files and .env are gitignored.
echo ""
echo -e "${BLUE}📝 Creating initial commit...${NC}"
git add .
git commit -q -m "Initial commit from go-htmx template"

# Success
echo ""
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo -e "${GREEN}🎉 Project '$PROJECT_NAME' created successfully!${NC}"
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo ""
echo -e "${BLUE}Next steps:${NC}"
echo -e "  ${YELLOW}cd $PROJECT_NAME${NC}"
echo -e "  ${YELLOW}make dev${NC}"
echo ""
echo -e "${BLUE}Your app will be available at:${NC}"
echo -e "  ${GREEN}http://localhost:7331${NC} (live reload)"
echo ""
