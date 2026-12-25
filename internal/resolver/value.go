package resolver

import (
	"fmt"
	"go/types"

	"github.com/AlekseyKanaev/lens/internal/analyzer"
	"github.com/AlekseyKanaev/lens/internal/parser"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

// A site always remembers the declaring field, including through collections.
// Paths identify a map side without embedding any data from a map key.
type site struct {
	parent     *projection.View
	field      *types.Var
	path, hint string
}

func (s site) child(path, hint string) site {
	s.path += path
	s.hint += hint
	return s
}

func (r *resolver) invalid(s site, reason string) *projection.Value {
	r.fail(s.parent, s.field, s.path, reason)
	return nil
}

func (r *resolver) expr(s site, input types.Type, expr *parser.Expr) *projection.Value {
	switch expr.Kind {
	case parser.Sequence:
		v := &projection.Value{Input: input}
		var elem types.Type
		switch t := input.Underlying().(type) {
		case *types.Array:
			v.Kind, v.Len, elem = projection.Array, t.Len(), t.Elem()
		case *types.Slice:
			v.Kind, elem = projection.Slice, t.Elem()
		default:
			return r.invalid(s, "[] requires a slice or array at this depth")
		}
		v.Elem = r.expr(s.child("[]", "Item"), elem, expr.Elem)
		if v.Elem == nil {
			return nil
		}
		v.ByteList = v.Kind == projection.Slice && v.Elem.Output == types.Typ[types.Uint8]
		return v
	case parser.Map:
		t, ok := input.Underlying().(*types.Map)
		if !ok {
			return r.invalid(s, "map[key]value requires a map at this depth")
		}
		v := &projection.Value{Input: input, Kind: projection.MapEntries}
		keys, values := expr.Key.Kind != parser.Exclude, expr.Elem.Kind != parser.Exclude
		if keys {
			v.Key = r.expr(s.child(".key", "Key"), t.Key(), expr.Key)
		}
		if values {
			v.Elem = r.expr(s.child(".value", "Value"), t.Elem(), expr.Elem)
		}
		if (keys && v.Key == nil) || (values && v.Elem == nil) {
			return nil
		}
		switch {
		case !keys:
			v.Kind = projection.MapValues
			v.ByteList = v.Elem.Output == types.Typ[types.Uint8]
		case !values:
			v.Kind = projection.MapKeys
			v.ByteList = v.Key.Output == types.Typ[types.Uint8]
		case isShow(expr.Key) && types.Identical(t.Key().Underlying(), types.Typ[types.String]):
			v.Kind = projection.MapObject
		}
		return v
	case parser.Chain:
		if isShow(expr) {
			return r.show(s, input, make(map[types.Type]bool))
		}
		pkg := r.pkg
		steps, err := analyzer.Check(pkg.Types, pkg.Sizes, input, expr.Steps)
		if err != nil {
			return r.invalid(s, err.Error())
		}
		return &projection.Value{Input: input, Kind: projection.Scalar, Output: steps[len(steps)-1].Output, Steps: steps}
	default:
		panic("resolver: excluded rule reached type analysis")
	}
}

func isShow(expr *parser.Expr) bool {
	return expr.Kind == parser.Chain && len(expr.Steps) == 1 && expr.Steps[0].Action == parser.Show
}

// show follows pointers and collections until it reaches a leaf or a view.
// A type like "type Tree []Tree" can cycle without visiting any struct.
func (r *resolver) show(s site, input types.Type, seen map[types.Type]bool) *projection.Value {
	source := types.Unalias(input)
	if seen[source] {
		return r.invalid(s, "recursive projection through a pointer or collection")
	}
	seen[source] = true
	v := &projection.Value{Input: input}
	switch t := source.Underlying().(type) {
	case *types.Basic:
		switch t.Kind() {
		case types.Complex64:
			v.Kind, v.Output = projection.Complex, types.Typ[types.Float32]
		case types.Complex128:
			v.Kind, v.Output = projection.Complex, types.Typ[types.Float64]
		case types.UnsafePointer:
			v.Kind, v.Output = projection.Redacted, types.Typ[types.String]
		default:
			// Project defined scalars to their underlying type to remove source methods.
			v.Kind, v.Output = projection.Scalar, types.Typ[t.Kind()]
		}
	case *types.Chan, *types.Signature:
		v.Kind, v.Output = projection.Redacted, types.Typ[types.String]
	case *types.Pointer:
		v.Kind = projection.Pointer
		v.Elem = r.show(s, t.Elem(), seen)
	case *types.Slice:
		v.Kind = projection.Slice
		v.Elem = r.show(s.child("[]", "Item"), t.Elem(), seen)
	case *types.Array:
		v.Kind, v.Len = projection.Array, t.Len()
		v.Elem = r.show(s.child("[]", "Item"), t.Elem(), seen)
	case *types.Map:
		return r.invalid(s, "bare show on a map requires explicit key and value rules, e.g. map[show]show")
	case *types.Struct:
		if n, ok := source.(*types.Named); ok && n.Obj().Pkg() != r.pkg.Types {
			return r.invalid(s, fmt.Sprintf("cannot project external struct %s with show, use a formatter or redact", n.Obj().Name()))
		}
		v.Kind = projection.Struct
		v.View = r.link(s, source)
	case *types.Interface:
		v.Kind = projection.Dynamic
		r.dynamic(s, t, v)
	default:
		return r.invalid(s, "unsupported type for show")
	}
	if (v.Kind == projection.Pointer || v.Kind == projection.Slice || v.Kind == projection.Array) && v.Elem == nil {
		return nil
	}
	return v
}
