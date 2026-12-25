package resolver

import (
	"fmt"
	"go/token"
	"go/types"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// One unconditional output file cannot safely carry different field policies
// for different builds. Only inspect the branches the resolver selected.
func (r *resolver) checkBuildConstraints() {
	p := r.plan
	seen := make(map[*token.File]bool)
	check := func(pos token.Pos, path string) {
		pos = r.pkg.BuildConstraint(pos)
		if !pos.IsValid() {
			return
		}
		file := p.Files.File(pos)
		if !seen[file] {
			seen[file] = true
			r.problems = append(r.problems, fmt.Errorf("%s: %s: projected declarations with build constraints are unsupported, move the model to an unconditional file", p.Position(pos), path))
		}
	}

	// Views store unaliased types. Values also retain the original input,
	// including aliases and named containers encountered along the way.
	inspect := func(t types.Type, path string) {
		if typ, ok := t.(interface{ Obj() *types.TypeName }); ok {
			check(typ.Obj().Pos(), path)
		}
	}
	var visit func(*projection.Value, string)
	visit = func(v *projection.Value, path string) {
		if v == nil {
			return
		}
		// A transform depends on its input type even when it consumes the
		// whole value. Only selected child rules have Key or Elem plans.
		inspect(v.Input, path)
		visit(v.Key, path)
		visit(v.Elem, path)
	}
	for _, v := range p.Views {
		inspect(v.Source, v.Path)
		for _, f := range v.Fields {
			path := v.Path + "." + f.Source.Name()
			// For "type Copy Original", the tags live on Original's fields.
			check(f.Source.Pos(), path)
			visit(f.Value, path)
		}
	}

	// Configured aliases can have build constraints of their own.
	for _, sw := range r.switches {
		for _, decl := range sw.declarations {
			check(decl.Pos(), sw.path)
		}
	}
}
