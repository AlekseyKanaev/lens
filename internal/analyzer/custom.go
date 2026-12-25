package analyzer

import (
	"fmt"
	"go/constant"
	"go/types"
	"strconv"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/parser"
)

func (s *Step) custom(pkg *types.Package, sizes types.Sizes, op parser.Step) error {
	if pkg == nil {
		return fmt.Errorf("missing source package")
	}
	fn, ok := pkg.Scope().Lookup(op.Function).(*types.Func)
	if !ok || fn.Pkg() != pkg {
		return fmt.Errorf("expected a function declared in the same package")
	}
	sig := fn.Signature()
	if sig.Recv() != nil || sig.TypeParams().Len() != 0 {
		return fmt.Errorf("requires a non-generic package function")
	}

	results := sig.Results()
	if results.Len() < 1 || results.Len() > 2 ||
		!types.Identical(results.At(0).Type(), types.Typ[types.String]) ||
		results.Len() == 2 && !types.Identical(results.At(1).Type(), types.Universe.Lookup("error").Type()) {
		return fmt.Errorf("must return string or (string, error)")
	}

	params := sig.Params()
	n := params.Len()
	if n == 0 {
		return fmt.Errorf("requires an input parameter")
	}
	count := 1 + len(op.Args)
	if sig.Variadic() {
		if count < n-1 {
			return fmt.Errorf("expected at least %d extra arguments, got %d", n-2, count-1)
		}
	} else if count != n {
		return fmt.Errorf("expected %d extra arguments, got %d", n-1, count-1)
	}

	// Lens always supplies separate arguments, never a slice expansion.
	parameter := func(i int) types.Type {
		if sig.Variadic() && i >= n-1 {
			return params.At(n - 1).Type().Underlying().(*types.Slice).Elem()
		}
		return params.At(i).Type()
	}
	s.Parameter = parameter(0)
	if !types.AssignableTo(s.Input, s.Parameter) {
		return fmt.Errorf("input is not assignable to the first parameter")
	}
	for i, arg := range op.Args {
		value, err := literal(arg, parameter(i+1), sizes)
		if err != nil {
			return fmt.Errorf("extra argument %d: %w", i+1, err)
		}
		s.Args = append(s.Args, value)
	}
	s.Function = fn
	s.Fallible = results.Len() == 2
	return nil
}

// Resolve bare tokens by the declared parameter type. Never reparse them
// as Go expressions or include their contents in diagnostics.
func literal(arg parser.Argument, param types.Type, sizes types.Sizes) (constant.Value, error) {
	b, ok := param.Underlying().(*types.Basic)
	if !ok {
		return nil, fmt.Errorf("requires a concrete string, bool or integer parameter")
	}
	switch {
	case b.Kind() == types.String:
		return constant.MakeString(arg.Value), nil
	case arg.Quoted:
		return nil, fmt.Errorf("quoted arguments require a string parameter")
	case b.Kind() == types.Bool:
		if arg.Value != "true" && arg.Value != "false" {
			return nil, fmt.Errorf("expected true or false")
		}
		return constant.MakeBool(arg.Value == "true"), nil
	case b.Info()&types.IsInteger != 0:
		if sizes == nil {
			return nil, fmt.Errorf("missing target sizes for integer parameter")
		}
		// Use decimal even with a leading zero. The emitter can safely use
		// the resulting constant's ExactString instead of the original text.
		bits := int(sizes.Sizeof(b) * 8)
		if b.Info()&types.IsUnsigned != 0 {
			n, err := strconv.ParseUint(strings.TrimPrefix(arg.Value, "+"), 10, bits)
			if err == nil {
				return constant.MakeUint64(n), nil
			}
		} else {
			n, err := strconv.ParseInt(arg.Value, 10, bits)
			if err == nil {
				return constant.MakeInt64(n), nil
			}
		}
		return nil, fmt.Errorf("expected a decimal integer that fits %s", b.Name())
	default:
		return nil, fmt.Errorf("requires a concrete string, bool or integer parameter")
	}
}
