package main

import (
	"strings"
	"testing"
)

func TestRewriteImports(t *testing.T) {
	const site = "example.org/shop"
	const nested = templateModule + "/shop"
	for _, tc := range []struct {
		name, file, old, module, before, after string
	}{
		{"rename", "p.go", site, nested, site, nested},
		{"gonew", "p.templ", site, site, templateModule, site},
		{"repeat nested rename", "p.templ", nested, nested, nested, nested},
		{"same prefix", "p.go", site, nested, site + "-other", site + "-other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const source = `package pages

import (
	"net/http"
	alias "MODULE/internal/site"
	"MODULE/templates/layouts"
)

// Keep example.org/shop/internal/site in this comment.
`
			src := strings.ReplaceAll(source, "MODULE", tc.before)
			got, err := rewriteImports(tc.file, src, tc.old, tc.module)
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.ReplaceAll(source, "MODULE", tc.after); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
