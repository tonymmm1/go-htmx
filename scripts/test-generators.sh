#!/usr/bin/env bash

# Smoke-test both generators after changing the project module path.

set -euo pipefail

readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly PROJECT_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"
readonly SOURCE_MODULE="$(awk '$1 == "module" { gsub(/"/, "", $2); print $2; exit }' "$PROJECT_ROOT/go.mod")"
readonly TEST_MODULE="example.com/scaffold/site"
readonly TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/go-htmx-generators.XXXXXX")"

cleanup() {
    case "$TEST_ROOT" in
        "${TMPDIR:-/tmp}"/go-htmx-generators.*) rm -rf -- "$TEST_ROOT" ;;
        *) echo "Refusing to remove unexpected test directory: $TEST_ROOT" >&2 ;;
    esac
}
trap cleanup EXIT

mkdir -p "$TEST_ROOT"
cp "$PROJECT_ROOT/go.mod" "$PROJECT_ROOT/go.sum" "$PROJECT_ROOT/Makefile" \
    "$PROJECT_ROOT/AGENTS.md" "$PROJECT_ROOT/README.md" "$PROJECT_ROOT/QUICKSTART.md" \
    "$PROJECT_ROOT/COMPARISON.md" "$PROJECT_ROOT/create-go-htmx.sh" \
    "$PROJECT_ROOT/.env.example" "$PROJECT_ROOT/docker-compose.yml" "$TEST_ROOT/"
cp -R "$PROJECT_ROOT/cmd" "$PROJECT_ROOT/internal" "$PROJECT_ROOT/static" \
    "$PROJECT_ROOT/templates" "$PROJECT_ROOT/scripts" "$PROJECT_ROOT/docs" \
    "$PROJECT_ROOT/styles" "$TEST_ROOT/"

replace_module() {
    local file="$1"
    local temporary="${file}.module-test"
    sed "s|$SOURCE_MODULE|$TEST_MODULE|g" "$file" > "$temporary"
    mv -- "$temporary" "$file"
}

replace_module "$TEST_ROOT/go.mod"
while IFS= read -r -d '' file; do
    replace_module "$file"
done < <(find "$TEST_ROOT/cmd" "$TEST_ROOT/internal" "$TEST_ROOT/static" "$TEST_ROOT/templates" -type f \( -name '*.go' -o -name '*.templ' \) -print0)

cd "$TEST_ROOT"
# As setup.sh does: a new module path can change how imports sort.
gofmt -w cmd internal static templates
go tool templ fmt templates
bash scripts/new-page.sh contact-us
bash scripts/new-component.sh feature-card

grep -Fq 'example.com/scaffold/site/templates/layouts' templates/pages/contact-us.templ
grep -Fq 'mux.HandleFunc("GET /contact-us", h.HandleContactUs)' internal/pages/pages.go
grep -Fq 'func (h *Handler) HandleContactUs' internal/pages/pages.go
grep -Fxq '	"/contact-us",' internal/pages/pages.go
grep -Fq 'RenderPage(w, r, http.StatusOK, pagetemplates.ContactUs())' internal/pages/pages.go
grep -Fq '@layouts.Layout(layouts.Meta{' templates/pages/contact-us.templ
grep -Fq 'Title:       "Contact Us",' templates/pages/contact-us.templ
grep -Fq 'Path:        "/contact-us",' templates/pages/contact-us.templ
grep -Fq 'templ FeatureCard(title string)' templates/components/feature-card.templ

# The generated route must be served by the new handler, not the 404 catch-all.
cat > internal/pages/generated_page_test.go <<'EOF'
package pages

import (
	"net/http"
	"strings"
	"testing"
)

func TestGeneratedPage(t *testing.T) {
	recorder := performRequest(http.MethodGet, "/contact-us", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /contact-us returned %d, want %d", recorder.Code, http.StatusOK)
	}
	body := recorder.Body.String()
	for _, expected := range []string{"<title>Contact Us · Go-HTMX</title>", "Welcome to the Contact Us page."} {
		if !strings.Contains(body, expected) {
			t.Errorf("GET /contact-us does not contain %q", expected)
		}
	}
}
EOF

go tool templ generate
go vet ./...
go test ./...

# A site with the demo content stripped must still build and pass its tests,
# and stripping twice must be harmless.
bash scripts/strip-examples.sh
bash scripts/strip-examples.sh
if grep -rnE --include='*.go' --include='*.templ' --exclude='*_templ.go' '/examples|HandleExample|registerExampleRoutes' internal templates; then
    echo "strip-examples.sh left references to the examples behind" >&2
    exit 1
fi
for removed in QUICKSTART.md COMPARISON.md create-go-htmx.sh; do
    if [[ -e "$removed" ]]; then
        echo "strip-examples.sh did not remove $removed" >&2
        exit 1
    fi
done
grep -Fxq '# site' README.md || { echo "strip-examples.sh did not rewrite README.md" >&2; exit 1; }
bash scripts/check-docs.sh
go tool templ generate
gofmt -l cmd internal static templates | grep . && { echo "strip-examples.sh left unformatted Go files" >&2; exit 1; }
go tool templ fmt -fail templates
go vet ./...
go test ./...

echo "Generator smoke test passed with module $TEST_MODULE"
