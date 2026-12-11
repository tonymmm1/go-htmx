#!/usr/bin/env bash

# Generate a page, handler, and route.
# Usage: bash scripts/new-page.sh contact-us

set -euo pipefail

readonly PAGE_NAME="${1:-}"
readonly NAV="${NAV:-false}"
readonly INDEX="${INDEX:-true}"
if [[ ! "$NAV" =~ ^(true|false)$ || ! "$INDEX" =~ ^(true|false)$ ]]; then
    echo "Error: NAV and INDEX must be true or false." >&2
    exit 1
fi
if [[ -z "$PAGE_NAME" ]]; then
    echo "Usage: bash scripts/new-page.sh <page-name>"
    echo "Example: bash scripts/new-page.sh contact-us"
    exit 1
fi

if [[ ! "$PAGE_NAME" =~ ^[a-zA-Z][a-zA-Z0-9]*([_-][a-zA-Z0-9]+)*$ ]]; then
    echo "Error: page name must start with a letter and contain only letters, numbers, hyphens, or underscores."
    exit 1
fi

readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly PROJECT_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

readonly MODULE_PATH="$(awk '$1 == "module" { gsub(/"/, "", $2); print $2; exit }' go.mod)"
if [[ -z "$MODULE_PATH" ]]; then
    echo "Error: could not determine the module path from go.mod."
    exit 1
fi

readonly PAGE_SLUG="$(printf '%s' "$PAGE_NAME" | tr '[:upper:]_' '[:lower:]-')"
readonly PAGE_COMPONENT="$(printf '%s\n' "$PAGE_NAME" | awk -F '[-_]' '{ for (i = 1; i <= NF; i++) printf "%s%s", toupper(substr($i, 1, 1)), substr($i, 2); print "" }')"
# Human-readable title, e.g. contact-us -> "Contact Us".
readonly PAGE_TITLE="$(printf '%s\n' "$PAGE_NAME" | awk -F '[-_]' '{ for (i = 1; i <= NF; i++) printf "%s%s%s", (i > 1 ? " " : ""), toupper(substr($i, 1, 1)), substr($i, 2); print "" }')"
readonly TEMPLATE_FILE="templates/pages/${PAGE_SLUG}.templ"
readonly TEST_FILE="internal/pages/${PAGE_SLUG}_page_test.go"
readonly LAYOUT="templates/layouts/layout.templ"
readonly HANDLERS_FILE="internal/pages/pages.go"
readonly HANDLERS_TMP="${HANDLERS_FILE}.tmp"
readonly TEMPLATE_TMP="${TEMPLATE_FILE}.tmp"
noindex=""
want_noindex=false
if [[ "$INDEX" == false ]]; then
    noindex=$'\n\t\tNoIndex:     true,'
    want_noindex=true
fi

for file in "$TEMPLATE_FILE" "$TEST_FILE"; do
    if [[ -e "$file" ]]; then
        echo "Error: $file already exists."
        exit 1
    fi
done

if grep -Eq "(^|[^[:alnum:]_])Handle${PAGE_COMPONENT}([^[:alnum:]_]|$)" internal/pages/*.go; then
    echo "Error: handler Handle${PAGE_COMPONENT} already exists."
    exit 1
fi

if grep -Fq "\"GET /${PAGE_SLUG}\"" internal/pages/*.go internal/server/*.go; then
    echo "Error: route /${PAGE_SLUG} already exists."
    exit 1
fi

for marker in "// scaffold:routes" "// scaffold:sitemap"; do
    if ! grep -Fq "$marker" "$HANDLERS_FILE"; then
        echo "Error: marker '$marker' not found in $HANDLERS_FILE."
        exit 1
    fi
done

if [[ "$NAV" == true ]] && ! grep -Fq '// scaffold:nav' "$LAYOUT"; then
    echo "Error: marker '// scaffold:nav' not found in $LAYOUT."
    exit 1
fi

trap 'rm -f -- "$HANDLERS_TMP" "$TEMPLATE_TMP" "$TEST_FILE.tmp" "$LAYOUT.tmp"' EXIT
mkdir -p templates/pages

cat > "$TEMPLATE_TMP" <<EOF
package pagetemplates

import "$MODULE_PATH/templates/layouts"

templ ${PAGE_COMPONENT}() {
	@layouts.Layout(layouts.Meta{
		Title:       "${PAGE_TITLE}",
		Description: "TODO: describe the ${PAGE_TITLE} page in one sentence.",
		Path:        "/${PAGE_SLUG}",${noindex}
	}) {
		<div class="container mx-auto px-4 py-8">
			<div class="prose lg:prose-xl mx-auto">
				<h1>${PAGE_TITLE}</h1>
				<p>Welcome to the ${PAGE_TITLE} page.</p>
				<div class="mt-8">
					<a href="/" class="btn btn-primary">Back to Home</a>
				</div>
			</div>
		</div>
	}
}
EOF

awk -v route="mux.HandleFunc(\"GET /${PAGE_SLUG}\", h.Handle${PAGE_COMPONENT})" -v path="\"/${PAGE_SLUG}\"," -v indexed="$INDEX" '
    /\/\/ scaffold:routes/ { print "\t" route }
    /\/\/ scaffold:sitemap/ && indexed == "true" { print "\t" path }
    { print }
' "$HANDLERS_FILE" > "$HANDLERS_TMP"

cat >> "$HANDLERS_TMP" <<EOF

func (h *Handler) Handle${PAGE_COMPONENT}(w http.ResponseWriter, r *http.Request) {
	RenderPage(w, r, http.StatusOK, pagetemplates.${PAGE_COMPONENT}())
}
EOF

cat > "$TEST_FILE.tmp" <<EOF
package pages

import (
	"net/http"
	"strings"
	"testing"
)

func Test${PAGE_COMPONENT}Page(t *testing.T) {
	recorder := performRequest(http.MethodGet, "/${PAGE_SLUG}", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /${PAGE_SLUG} returned %d, want %d", recorder.Code, http.StatusOK)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "<title>${PAGE_TITLE} · ") {
		t.Error("missing ${PAGE_TITLE} page title")
	}
	wantNoIndex := ${want_noindex}
	if strings.Contains(body, \`<meta name="robots" content="noindex">\`) != wantNoIndex {
		t.Error("unexpected robots metadata for /${PAGE_SLUG}")
	}
}
EOF

gofmt -w "$HANDLERS_TMP" "$TEST_FILE.tmp"
if [[ "$NAV" == true ]]; then
    awk -v link="@navLink(meta.Path, \"/${PAGE_SLUG}\", \"${PAGE_TITLE}\")" '
        /\/\/ scaffold:nav/ { print substr($0, 1, index($0, "//") - 1) link }
        { print }
    ' "$LAYOUT" > "$LAYOUT.tmp"
    mv -- "$LAYOUT.tmp" "$LAYOUT"
fi
mv -- "$TEMPLATE_TMP" "$TEMPLATE_FILE"
mv -- "$HANDLERS_TMP" "$HANDLERS_FILE"
mv -- "$TEST_FILE.tmp" "$TEST_FILE"
trap - EXIT

echo "Created $TEMPLATE_FILE and $TEST_FILE"
echo "Added /${PAGE_SLUG} and Handle${PAGE_COMPONENT} (nav=$NAV, sitemap=$INDEX)"
echo "Run 'make generate' (or leave 'make dev' running) to generate the Go template."
