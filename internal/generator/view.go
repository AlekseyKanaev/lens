package generator

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

func (g *emitter) valueType(v *projection.Value) string {
	switch v.Kind {
	case projection.Scalar, projection.Redacted:
		return g.goType(v.Output)
	case projection.Complex:
		component := g.goType(v.Output)
		return fmt.Sprintf("struct { Real %s `json:\"real\"`; Imag %s `json:\"imag\"` }", component, component)
	case projection.Struct:
		return v.View.Name
	case projection.Pointer:
		return "*" + g.valueType(v.Elem)
	case projection.Array:
		return fmt.Sprintf("[%d]%s", v.Len, g.valueType(v.Elem))
	case projection.Slice, projection.MapValues:
		return "[]" + g.valueType(v.Elem)
	case projection.MapKeys:
		return "[]" + g.valueType(v.Key)
	case projection.MapObject:
		return "map[string]" + g.valueType(v.Elem)
	case projection.MapEntries:
		return "[]" + g.runtime("Entry") + "[" + g.valueType(v.Key) + "," + g.valueType(v.Elem) + "]"
	case projection.Dynamic:
		return "any"
	default:
		panic("generator: unknown projected type")
	}
}

// Each word holds 64 optional fields. A root borrows the next free
// bit for nil when there is one, otherwise it gets a separate flag.
const wordBits = 64

func presenceWords(v *projection.View) int {
	return (v.Optional + wordBits - 1) / wordBits
}

func separateNilFlag(v *projection.View) bool {
	return v.IsRoot() && v.Optional%wordBits == 0
}

func word(v *projection.View, index int) string {
	if presenceWords(v) <= 1 {
		return "presence"
	}
	return fmt.Sprintf("presence[%d]", index/wordBits)
}

func bitTest(v *projection.View, index int) string {
	return fmt.Sprintf("v.%s & (1 << %d) != 0", word(v, index), index%wordBits)
}

func (g *emitter) declare(v *projection.View) {
	g.line("type %s struct {", v.Name)
	for _, f := range v.Fields {
		tag := "json:" + strconv.Quote(f.Key)
		if strings.ContainsRune(tag, '`') {
			tag = strconv.Quote(tag)
		} else {
			tag = "`" + tag + "`"
		}
		g.line("%s %s %s", f.Source.Name(), g.valueType(f.Value), tag)
	}
	n := presenceWords(v)
	if n > 1 {
		g.line("presence [%d]uint64", n)
	} else if n == 1 {
		g.line("presence uint64")
	}
	if separateNilFlag(v) {
		g.line("nilRoot bool")
	}
	g.line("}")
	if separateNilFlag(v) {
		g.line("func (v %s) IsNil() bool {return v.nilRoot}", v.Name)
	} else if v.IsRoot() {
		g.line("func (v %s) IsNil() bool {return %s}", v.Name, bitTest(v, v.Optional))
	}
	for _, f := range v.Fields {
		if i := f.OptionalIndex; i >= 0 {
			g.line("func (v %s) Has%s() bool {return %s}", v.Name, f.Source.Name(), bitTest(v, i))
		}
	}
	g.line("")
}
