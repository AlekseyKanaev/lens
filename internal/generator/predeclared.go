package generator

import (
	"fmt"
	"go/scanner"
	"go/token"
	"go/types"
)

// Go permits a declaration such as func recover() in a package. A call
// to it can compile while defeating the generated panic guard. Check the
// actual emitted identifiers so unused builtins do not restrict packages.
// Count explicit @function calls separately. They intentionally refer to
// package functions and may even share a name with a builtin.
func (g *emitter) checkPredeclared() error {
	scope := g.plan.Types.Scope()
	shadowed := make(map[string]types.Object)
	for _, name := range types.Universe.Names() {
		if obj := scope.Lookup(name); obj != nil {
			shadowed[name] = obj
		}
	}
	if len(shadowed) == 0 {
		return nil
	}

	// Scan only the body, excluding the package clause and imports. Struct
	// tags, string literals, comments and qualified selectors aren't references.
	var s scanner.Scanner
	f := token.NewFileSet().AddFile("", -1, g.body.Len())
	s.Init(f, g.body.Bytes(), nil, 0)
	var prev token.Token
	for {
		_, tok, name := s.Scan()
		if tok == token.EOF {
			return nil
		}
		if tok == token.IDENT && prev != token.PERIOD && shadowed[name] != nil {
			if g.explicitCalls[name] == 0 {
				pos := g.plan.Position(shadowed[name].Pos())
				return fmt.Errorf("%s: package declaration shadows predeclared %s required by generated code", pos, name)
			}
			g.explicitCalls[name]--
		}
		prev = tok
	}
}
