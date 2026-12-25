package loader

import (
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/token"
	"io"
	"strings"
)

// BuildConstraint returns the first build-dependent declaration in a type's
// definition chain, or token.NoPos. Use physical files even with //line.
func (p *Package) BuildConstraint(pos token.Pos) token.Pos {
	if len(p.constrained) == 0 {
		return token.NoPos
	}
	// Input can be partially type-checked while waiting for generated APIs.
	// Bound traversal so even an invalid cycle terminates.
	for range len(p.typeSource) + 1 {
		if p.constrained[p.Files.File(pos)] {
			return pos
		}
		pos = p.typeSource[pos]
		if !pos.IsValid() {
			break
		}
	}
	return token.NoPos
}

func constrainedFile(name string, file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				return true
			}
		}
	}
	for _, imp := range file.Imports {
		if imp.Path.Value == `"C"` || imp.Path.Value == "`C`" {
			return true
		}
	}
	// Use Go's own filename rules without maintaining a table of targets.
	// No known platform suffix matches a context with empty GOOS/GOARCH.
	// The placeholder file keeps the check independent of filesystem reads.
	ctx := build.Context{OpenFile: func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package p")), nil
	}}
	match, err := ctx.MatchFile("", name)
	return err != nil || !match
}
