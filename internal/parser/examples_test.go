package parser

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Only inspect field declarations. The prototype tests also contain
// intentionally malformed tag strings.
func TestExampleStructTags(t *testing.T) {
	files := token.NewFileSet()
	found := 0
	inspect := func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := goparser.ParseFile(files, path, nil, goparser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			field, ok := n.(*ast.Field)
			if !ok || field.Tag == nil {
				return true
			}
			pos := files.Position(field.Tag.Pos())
			tag, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				t.Fatalf("%s: %v", pos, err)
			}
			if strings.Contains(tag, "lens") {
				found++
				checkExampleTag(t, pos.String(), tag)
			}
			return true
		})
		return nil
	}
	for _, dir := range []string{"../../examples", "../fixtures", "../../benchmarks"} {
		found = 0
		if err := filepath.WalkDir(dir, inspect); err != nil {
			t.Fatal(err)
		}
		if found == 0 {
			t.Errorf("no Lens struct tags found in %s", dir)
		}
	}
}

func TestDocumentedTags(t *testing.T) {
	for _, path := range []string{
		"DESIGN.md", "README.md",
		"examples/README.md", "examples/maps.md",
		"internal/fixtures/README.md",
		"benchmarks/chaining/README.md", "benchmarks/presence/README.md",
	} {
		doc, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for i, line := range strings.Split(string(doc), "\n") {
			// Go struct tags and Markdown inline code both use backticks.
			for j, code := range strings.Split(line, "`") {
				if j%2 == 0 || !strings.Contains(code, "lens") || !strings.Contains(code, `:"`) {
					continue
				}
				found++
				tag := strings.ReplaceAll(code, `\|`, "|")
				pos := fmt.Sprintf("%s:%d", path, i+1)
				switch tag {
				case `lens-all:"-" lens-debug:"show"`, `lens:"emial"`:
					if _, err := ParseTag(tag, []string{"audit", "debug"}); err == nil {
						t.Errorf("%s: accepted invalid example %q", pos, tag)
					}
				default:
					checkExampleTag(t, pos, tag)
				}
			}
		}
		if found == 0 {
			t.Errorf("no Lens tags found in %s", path)
		}
	}
}

// Cross-check full tag decoding against Go's struct tag lookup and parsing
// the individual rule. This also covers escaped quotes and multiple views.
func checkExampleTag(t *testing.T, pos, tag string) {
	t.Helper()
	got, err := ParseTag(tag, []string{"audit", "debug"})
	if err != nil {
		t.Errorf("%s: ParseTag(%q): %v", pos, tag, err)
		return
	}
	for _, view := range []string{"", "all", "audit", "debug"} {
		key := "lens"
		if view != "" {
			key += "-" + view
		}
		value, ok := reflect.StructTag(tag).Lookup(key)
		if !ok {
			continue
		}
		want, err := Parse(value)
		if err != nil {
			t.Errorf("%s: Parse(%q): %v", pos, value, err)
		} else if want == nil || !reflect.DeepEqual(got.rules[view], want) {
			t.Errorf("%s: %s rule differs from Parse(%q): got %#v, want %#v", pos, key, value, got.rules[view], want)
		}
	}
}
