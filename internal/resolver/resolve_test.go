package resolver

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

// Keep resolver tests independent of the filesystem, module and host word size.
func resolveSource(t *testing.T, src string, cfg config.Config) (*projection.Plan, error) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "model.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	tc := types.Config{Sizes: types.SizesFor("gc", "amd64")}
	pkg, err := tc.Check("example.com/model", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded := &loader.Package{Types: pkg, Files: fset, Sizes: tc.Sizes}
	roots := slices.Clone(cfg.Types)
	slices.Sort(roots)
	for _, name := range roots {
		loaded.Roots = append(loaded.Roots, pkg.Scope().Lookup(name).Type().(*types.Named))
	}
	return Resolve(loaded, cfg)
}
