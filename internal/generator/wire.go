package generator

import (
	"fmt"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// The same Go type can have different encodings, e.g. a buffer of bytes
// versus a list of projected uint8 elements. Include the child conversions.
type wireShape struct{ typ, key, elem string }

// wireHelper returns an empty name for values that can be serialized as-is.
// Generated views handle their own children. Collections only need a temporary
// representation when a child can change shape (e.g. a float to a string).
func (g *emitter) wireHelper(v *projection.Value, hint string) string {
	if v == nil {
		return ""
	}
	var key, elem string
	switch v.Kind {
	case projection.Scalar:
		if !v.IsFloat() {
			return ""
		}
	case projection.Complex:
		elem = g.wireHelper(&projection.Value{Kind: projection.Scalar, Output: v.Output}, hint+"Part")
	case projection.Pointer:
		// Unwrap nil explicitly. A typed nil view pointer implements
		// LogValuer, but cannot call its value receiver.
		elem = g.wireHelper(v.Elem, hint+"Target")
	case projection.Array, projection.Slice, projection.MapObject, projection.MapEntries, projection.MapKeys, projection.MapValues:
		key = g.wireHelper(v.Key, hint+"Key")
		elem = g.wireHelper(v.Elem, hint+"Item")
		// Map sides and explicit element projections can share slice helpers.
		if v.Kind == projection.MapKeys {
			key, elem = "", key
		}
		if v.ByteList {
			// encoding/json would otherwise encode the list as Base64.
			elem = "int"
		}
		if key == "" && elem == "" {
			return ""
		}
	default:
		return ""
	}

	shape := wireShape{g.valueType(v), key, elem}
	if g.wire.helpers == nil {
		g.wire.helpers = make(map[wireShape]string)
	}
	if fn := g.wire.helpers[shape]; fn != "" {
		return fn
	}
	fn := g.fresh("lensWire" + hint)
	g.wire.helpers[shape] = fn
	g.emitWireHelper(fn, v.Kind, shape)
	return fn
}

func (g *emitter) nonFinite(expr string) string {
	math := g.use("math")
	return fmt.Sprintf("%s.IsNaN(float64(%s)) || %s.IsInf(float64(%s), 0)", math, expr, math, expr)
}

func wireCall(helper, expr string) string {
	if helper == "" {
		return expr
	}
	return helper + "(" + expr + ")"
}

func (g *emitter) emitWireHelper(name string, kind projection.Kind, shape wireShape) {
	g.line("func %s(value %s) any {", name, shape.typ)
	switch kind {
	case projection.Scalar:
		g.line("if %s { return %s }", g.nonFinite("value"), g.redactionLiteral)
		g.line("return value")
	case projection.Complex:
		g.line("return struct { Real any `json:\"real\"`; Imag any `json:\"imag\"` }{%s, %s}",
			wireCall(shape.elem, "value.Real"), wireCall(shape.elem, "value.Imag"))
	case projection.Pointer:
		g.line("if value == nil { return nil }")
		g.line("return %s", wireCall(shape.elem, "*value"))
	default:
		if kind != projection.Array {
			g.line("if value == nil { return nil }")
		}
		if shape.typ == "[]float32" || shape.typ == "[]float64" {
			// Keep the detached typed slice unless an element needs a string marker.
			g.line("for _, n := range value {")
			g.line("if %s {", g.nonFinite("n"))
			g.emitWireCollection(kind, shape)
			g.line("}")
			g.line("}")
			g.line("return value")
		} else {
			g.emitWireCollection(kind, shape)
		}
	}
	g.line("}")
	g.line("")
}

func (g *emitter) emitWireCollection(kind projection.Kind, shape wireShape) {
	switch kind {
	case projection.MapObject:
		g.line("out := make(map[string]any, len(value))")
	case projection.MapEntries:
		g.line("out := make([]struct { Key any `json:\"key\"`; Value any `json:\"value\"` }, len(value))")
	default:
		g.line("out := make([]any, len(value))")
	}
	g.line("for i, item := range value {")
	if kind == projection.MapEntries {
		g.line("out[i].Key = %s", wireCall(shape.key, "item.Key"))
		g.line("out[i].Value = %s", wireCall(shape.elem, "item.Value"))
	} else {
		g.line("out[i] = %s", wireCall(shape.elem, "item"))
	}
	g.line("}")
	g.line("return out")
}
