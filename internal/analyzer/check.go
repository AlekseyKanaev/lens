// Package analyzer checks Lens transformation chains against Go types.
package analyzer

import (
	"fmt"
	"go/constant"
	"go/types"

	"github.com/AlekseyKanaev/lens/internal/parser"
)

// Step is a resolved transformation. Only checked constants and the actual
// function binding cross the boundary from parsing to code generation.
type Step struct {
	Action         parser.Action
	Offset         int
	Input, Output  types.Type
	Prefix, Suffix int
	Function       *types.Func
	Parameter      types.Type       // first individual argument, including for func(...T)
	Args           []constant.Value // additional literal arguments
	// Fallible indicates a built-in validation failure or an error result.
	// All custom calls still need panic protection.
	Fallible bool
}

// Chain holds the steps in the order in which the caller must apply them.
type Chain []Step

// CanFail includes panics in custom functions without an error result.
func (c Chain) CanFail() bool {
	for _, step := range c {
		if step.Fallible || step.Function != nil {
			return true
		}
	}
	return false
}

// Check resolves a parsed chain at the depth selected by the caller.
// The resolver handles exclusions, show and collection traversal separately.
// sizes describes the target package, which can differ from the host.
func Check(pkg *types.Package, sizes types.Sizes, input types.Type, steps []parser.Step) (Chain, error) {
	if len(steps) == 0 {
		return nil, fmt.Errorf("empty action chain")
	}
	resolved := make(Chain, len(steps))
	for i, op := range steps {
		s := Step{
			Action: op.Action, Offset: op.Offset, Prefix: op.Prefix, Suffix: op.Suffix,
			Input: input, Output: types.Typ[types.String],
		}
		if input == nil || types.Identical(input, types.Typ[types.Invalid]) {
			return nil, fmt.Errorf("%s: invalid input type", op.Action)
		}
		if op.Action == parser.Custom {
			if err := s.custom(pkg, sizes, op); err != nil {
				return nil, fmt.Errorf("@%s: %w", op.Function, err)
			}
		} else if err := s.builtin(sizes); err != nil {
			return nil, fmt.Errorf("%s: %w", op.Action, err)
		}
		resolved[i] = s
		input = s.Output
	}
	return resolved, nil
}

func (s *Step) builtin(sizes types.Sizes) error {
	u := s.Input.Underlying()
	switch s.Action {
	case parser.Redact:
		// A constant replacement never needs to examine the input.
	case parser.Mask:
		if sizes == nil {
			return fmt.Errorf("missing target sizes for mask counts")
		}
		bits := sizes.Sizeof(types.Typ[types.Int]) * 8
		limit := uint64(1)<<(bits-1) - 1
		if s.Prefix < 0 || s.Suffix < 0 || uint64(s.Prefix) > limit || uint64(s.Suffix) > limit {
			return fmt.Errorf("counts must be nonnegative and fit the target int")
		}
		if byteBuffer(u) {
			if s.Prefix != 0 || s.Suffix != 0 {
				return fmt.Errorf("convert bytes with text, hex or base64 before partial masking")
			}
		} else if !types.Identical(u, types.Typ[types.String]) {
			return fmt.Errorf("requires a string or byte buffer")
		}
	case parser.MaskEmail:
		if !types.Identical(u, types.Typ[types.String]) {
			return fmt.Errorf("requires a string")
		}
		s.Fallible = true
	case parser.Text, parser.Hex, parser.Base64:
		if !byteBuffer(u) {
			return fmt.Errorf("requires a byte slice or array")
		}
		s.Fallible = s.Action == parser.Text
	case parser.Length:
		switch u.(type) {
		case *types.Array, *types.Slice, *types.Map:
		default:
			if !types.Identical(u, types.Typ[types.String]) {
				return fmt.Errorf("requires a string, slice, array or map")
			}
		}
		s.Output = types.Typ[types.Int]
	case parser.Present:
		switch u.(type) {
		case *types.Pointer, *types.Slice, *types.Map:
		default:
			b, ok := u.(*types.Basic)
			if !ok || b.Info()&(types.IsBoolean|types.IsNumeric|types.IsString) == 0 {
				return fmt.Errorf("requires a scalar, pointer, slice or map")
			}
		}
		s.Output = types.Typ[types.Bool]
	case parser.Millis:
		if !timeType(s.Input, "Duration") {
			return fmt.Errorf("requires time.Duration")
		}
		s.Output = types.Typ[types.Int64]
	case parser.RFC3339:
		if !timeType(s.Input, "Time") {
			return fmt.Errorf("requires time.Time")
		}
	default:
		return fmt.Errorf("unsupported transformation")
	}
	return nil
}

// Underlying unwraps a defined buffer type, but the element itself must
// be identical to byte so an encoder can consume the slice directly.
func byteBuffer(u types.Type) bool {
	switch t := u.(type) {
	case *types.Array:
		return types.Identical(t.Elem(), types.Typ[types.Uint8])
	case *types.Slice:
		return types.Identical(t.Elem(), types.Typ[types.Uint8])
	default:
		return false
	}
}

func timeType(t types.Type, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "time" && n.Obj().Name() == name
}
