// Command setup rewrites local imports and optional branding in a new site.
// templ files start with Go package and import declarations.
package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const templateModule = "github.com/tonymmm1/go-htmx"

func main() {
	log.SetFlags(0)
	old := flag.String("from", "", "previous module path")
	module := flag.String("to", "", "new module path")
	name := flag.String("name", "", "site name")
	origin := flag.String("url", "", "canonical HTTP(S) origin")
	flag.Parse()
	if *old == "" || *module == "" || flag.NArg() != 0 {
		log.Fatal("expected -from and -to module paths")
	}

	if *origin != "" {
		u, err := url.Parse(*origin)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
			u.User != nil || (u.Path != "" && u.Path != "/") || u.RawPath != "" || strings.ContainsAny(*origin, "?#") {
			log.Fatal("expected an HTTP(S) origin such as https://example.com")
		}
		*origin = strings.TrimSuffix(*origin, "/")
	}

	for _, root := range []string{"cmd", "internal", "static", "templates"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.Type().IsRegular() || strings.HasSuffix(path, "_templ.go") {
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".templ" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text, err := rewriteImports(path, string(src), *old, *module)
			if err != nil {
				return err
			}
			if filepath.ToSlash(path) == "internal/site/site.go" {
				for key, value := range map[string]string{"Name": *name, "URL": *origin} {
					if value == "" {
						continue
					}
					line := regexp.MustCompile("(?m)^[ \\t]*" + key + "[ \\t]*=.*$")
					if !line.MatchString(text) {
						return fmt.Errorf("%s: missing %s", path, key)
					}
					text = line.ReplaceAllStringFunc(text, func(string) string {
						return "\t" + key + " = " + strconv.Quote(value)
					})
				}
			}
			if text == string(src) {
				return nil
			}
			return os.WriteFile(path, []byte(text), 0644)
		})
		if err != nil {
			log.Fatal(err)
		}
	}
}

func rewriteImports(path, src, old, module string) (string, error) {
	// gonew fixes .go imports, leaving the original module in .templ files.
	if old == module && !strings.HasSuffix(path, ".templ") {
		return src, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ImportsOnly)
	if err != nil {
		return "", err
	}
	// Work backwards so replacements cannot invalidate earlier byte offsets.
	for i := len(file.Imports) - 1; i >= 0; i-- {
		lit := file.Imports[i].Path
		value, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", err
		}
		suffix, local := strings.CutPrefix(value, old+"/")
		if old == module || !local {
			// Already-renamed imports may themselves start with templateModule.
			if !strings.HasSuffix(path, ".templ") || strings.HasPrefix(value, module+"/") {
				continue
			}
			suffix, local = strings.CutPrefix(value, templateModule+"/")
		}
		if local {
			start, end := fset.Position(lit.Pos()).Offset, fset.Position(lit.End()).Offset
			src = src[:start] + strconv.Quote(module+"/"+suffix) + src[end:]
		}
	}
	return src, nil
}
