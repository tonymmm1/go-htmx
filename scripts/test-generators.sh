#!/usr/bin/env bash

# Exercise the actual scaffolder and the checks that ship in its output.

set -euo pipefail

readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly PROJECT_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"
readonly TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/go-htmx-generators.XXXXXX")"

cleanup() {
    case "$TEST_ROOT" in
        "${TMPDIR:-/tmp}"/go-htmx-generators.*) rm -rf -- "$TEST_ROOT" ;;
        *) echo "Refusing to remove unexpected test directory: $TEST_ROOT" >&2 ;;
    esac
}
trap cleanup EXIT

# Snapshot the working tree, including uncommitted changes, without .env,
# generated files, or the developer's git history and configuration.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME="Generator Test" GIT_AUTHOR_EMAIL="generator@example.com"
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
cd "$PROJECT_ROOT"
mkdir "$TEST_ROOT/template"
cp -R cmd internal static templates scripts docs styles .github .gitignore .env.example Dockerfile .dockerignore \
    go.mod go.sum Makefile AGENTS.md README.md docker-compose.yml setup.sh create-go-htmx.sh \
    "$TEST_ROOT/template/"
for doc in QUICKSTART.md COMPARISON.md; do
    if [[ -f "$doc" ]]; then cp "$doc" "$TEST_ROOT/template/"; fi
done
cd "$TEST_ROOT/template"
git init -q
git add .
git commit -qm "Template under test"
export GO_HTMX_TEMPLATE_REPO="file://$PWD"

# Reuse the parent's pinned downloads. install-tools.sh still checks both hashes.
cd "$TEST_ROOT"
export GO_HTMX_TOOLS_CACHE="$PROJECT_ROOT/.tools"

# Default demo, then the manual cleanup path. A second setup must leave a
# module nested under the original template path alone.
bash template/create-go-htmx.sh demo github.com/tonymmm1/go-htmx/demo
(
    cd demo
    [[ ! -e create-go-htmx.sh && -e templates/pages/examples.templ ]]
    make setup
    git diff --exit-code
    make check
    make strip-examples
    make strip-examples
    for removed in QUICKSTART.md COMPARISON.md create-go-htmx.sh templates/pages/examples.templ; do
        [[ ! -e "$removed" ]] || { echo "Still present: $removed"; exit 1; }
    done
    if grep -E '/examples|HandleExample|registerExampleRoutes' internal/pages/*.go templates/{layouts,pages}/*.templ; then
        echo "Demo references remain after cleanup" >&2
        exit 1
    fi
    make check
)

# Clean creation, customized branding, and a second, different module name.
brand='Oak & Pine "Studio"'
bash template/create-go-htmx.sh studio example.org/initial --local --clean --name "$brand" --url https://studio.example/
cd studio
[[ -f .env && -f Dockerfile && ! -e QUICKSTART.md && ! -e templates/pages/examples.templ ]]
git diff --exit-code
git check-ignore -q .env
grep -Fxq "# $brand" README.md
grep -Fq 'https://studio.example"' internal/site/site.go
grep -Fq 'Oak & Pine \"Studio\"' internal/site/site.go
make setup MODULE=example.org/studio

# Avoid collisions with pages that already exist in the project under test.
slug="scaffold-$$"
make new-page NAME="$slug-more" NAV=true
make new-page "$slug" INDEX=false
make new-component NAME="$slug-card"
grep -Fq "example.org/studio/templates/layouts" "templates/pages/$slug.templ"
grep -Fq "@navLink(meta.Path, \"/$slug-more\"" templates/layouts/layout.templ
grep -Fxq "	\"/$slug-more\"," internal/pages/pages.go
if grep -Fxq "	\"/$slug\"," internal/pages/pages.go; then
    echo "INDEX=false added a sitemap entry" >&2
    exit 1
fi
[[ -f "internal/pages/${slug}_page_test.go" && -f "templates/components/$slug-card.templ" ]]
for name in healthz "$slug"; do
    if make new-page NAME="$name" > ../duplicate.log 2>&1 || ! grep -Fq 'already exists' ../duplicate.log; then
        echo "Expected a collision for $name" >&2
        cat ../duplicate.log >&2
        exit 1
    fi
done
if make -n new-component clean-all | grep -q 'go clean'; then
    echo "Generator name triggered a Make target" >&2
    exit 1
fi
make check
[[ -x bin/server ]]
echo "Generator lifecycle passed"
