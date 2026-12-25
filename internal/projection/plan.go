// Package projection describes the checked data shared by the resolver
// and generator. It has no package loading or configuration responsibilities.
package projection

import (
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/AlekseyKanaev/lens/internal/analyzer"
)

// Plan contains one shared View per reachable type and projection. Roots
// are also in Views. No plan is returned if any projection is invalid.
type Plan struct {
	Types     *types.Package
	Files     *token.FileSet
	Functions bool // true for standalone entry points
	JSON      bool // JSON convenience method, independent of MarshalJSON
	Slog      bool
	Zap       bool
	Redaction string                  // placeholder for explicit redaction and runtime failures
	Imports   map[string]types.Object // names in active source files that conflict with new package declarations
	Roots     []*View
	Views     []*View
}

// Position keeps diagnostics package-relative on every machine.
func (p *Plan) Position(pos token.Pos) token.Position {
	loc := p.Files.Position(pos)
	if loc.Filename != "" {
		loc.Filename = filepath.Base(loc.Filename)
	}
	return loc
}

// View records the selected fields in source order. Entry names the public
// projection method or function and is empty for nested-only views.
type View struct {
	Source     types.Type
	Projection string // "" for the default
	Path       string // first path from a root, for diagnostics
	Name       string
	Entry      string
	Fields     []*Field
	Optional   int // field presence bits, independent of the root nil marker
}

// IsRoot reports whether the view has a public projection entry point.
func (v *View) IsRoot() bool { return v.Entry != "" }

// Field records the resolved output name, presence policy and shape.
type Field struct {
	Source        *types.Var
	Key           string
	Value         *Value
	Inline        bool
	OptionalIndex int // -1 for required fields
}

// Kind describes the output shape and how to construct it.
type Kind uint8

const (
	Scalar   Kind = iota + 1 // a plain scalar or a chain's final result
	Complex                  // separate real and imaginary components
	Redacted                 // show on a value with no plain representation
	Struct
	Pointer
	Slice
	Array
	MapObject  // map[string]V
	MapEntries // []lens.Entry[K,V]
	MapKeys    // []K
	MapValues  // []V
	Dynamic    // generated type switch, with redaction on an unmatched value
)

// Value describes both the source type and the detached result. Composite
// results refer to projected children, never the source struct's method set.
// For maps a nil Key or Elem means that the side is deliberately skipped.
type Value struct {
	Input    types.Type
	Kind     Kind
	Output   types.Type // scalar type, or the component type for Complex
	Steps    analyzer.Chain
	View     *View // Struct
	Key      *Value
	Elem     *Value
	Len      int64  // Array
	ByteList bool   // []uint8 projected as individual numbers
	Cases    []Case // Dynamic
}

// Case distinguishes a concrete value from its pointer form. A matching
// typed nil pointer is handled before projecting its target.
type Case struct {
	Type types.Type
	View *View
}

// IsFloat identifies scalar outputs requiring non-finite number handling.
func (v *Value) IsFloat() bool {
	if v.Kind != Scalar {
		return false
	}
	b, ok := v.Output.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}
