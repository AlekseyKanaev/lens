package generator

import (
	"cmp"
	"go/types"
	"strconv"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// projector emits a single traversal and its transformation helpers.
type projector struct {
	*emitter
	view    *projection.View
	locals  map[string]int
	helpers []transformHelper
}

// Locals may be reused across projections. Reserve all package names so
// a call such as @src still resolves to the application function.
func (p *projector) fresh(prefix string) string {
	for {
		name := prefix
		if i := p.locals[prefix]; i != 0 {
			name += strconv.Itoa(i)
		}
		p.locals[prefix]++
		if !p.used[name] {
			return name
		}
	}
}

func (g *emitter) projection(v *projection.View) {
	p := &projector{emitter: g, view: v, locals: make(map[string]int)}
	src, out := p.fresh("src"), p.fresh("out")
	input := src + " *" + g.goType(v.Source)
	if v.IsRoot() {
		signature := "(" + input + ") " + v.Entry + "()"
		if g.plan.Functions {
			signature = v.Entry + "(" + input + ")"
		}
		g.line("func %s %s { return %s(%s) }", signature, v.Name, g.project[v], src)
		g.line("")
	}

	g.line("func %s(%s) (%s %s) {", g.project[v], input, out, v.Name)
	if v.IsRoot() {
		g.line("if %s == nil {", src)
		if separateNilFlag(v) {
			g.line("%s.nilRoot = true", out)
		} else {
			g.line("%s.%s = 1 << %d", out, word(v, v.Optional), v.Optional%wordBits)
		}
		g.line("return")
		g.line("}")
	}
	p.fields(src, out)
	g.line("return")
	g.line("}")
	g.line("")
	for _, h := range p.helpers {
		p.transformHelper(h)
	}
}

// Accumulate each presence word locally and write it once on return.
func (p *projector) fields(src, out string) {
	v := p.view
	bits := make([]string, presenceWords(v))
	for i := range bits {
		bits[i] = p.fresh("bits")
		p.line("var %s uint64", bits[i])
	}
	for _, f := range v.Fields {
		name := f.Source.Name()
		source := src + "." + name
		guard := false
		if i := f.OptionalIndex; i >= 0 {
			if condition := nonempty(source, f.Source.Type(), false); condition != "true" {
				guard = true
				p.line("if %s {", condition)
			}
			p.line("%s |= 1 << %d", bits[i/wordBits], i%wordBits)
		}
		if guard {
			p.nonNilValue(out+"."+name, source, f.Value, name)
			p.line("}")
		} else {
			p.value(out+"."+name, source, f.Value, name)
		}
	}
	for i, b := range bits {
		p.line("%s.%s = %s", out, word(v, i*wordBits), b)
	}
}

// present distinguishes nil and initialized empty collections. omitempty
// checks their length instead. Neither inspects the transformed value.
func nonempty(src string, input types.Type, present bool) string {
	switch t := input.Underlying().(type) {
	case *types.Struct:
		return "true"
	case *types.Slice, *types.Map, *types.Array:
		if !present {
			return "len(" + src + ") != 0"
		}
	case *types.Basic:
		switch {
		case t.Info()&types.IsBoolean != 0:
			return "bool(" + src + ")"
		case t.Info()&types.IsString != 0:
			return src + ` != ""`
		case t.Info()&types.IsNumeric != 0:
			return src + " != 0"
		}
	}
	return src + " != nil"
}

func (p *projector) value(dst, src string, v *projection.Value, suffix string) {
	switch v.Kind {
	case projection.Pointer, projection.Slice, projection.MapObject, projection.MapEntries, projection.MapKeys, projection.MapValues:
		p.line("if %s != nil {", src)
		p.nonNilValue(dst, src, v, suffix)
		p.line("}")
	default:
		p.nonNilValue(dst, src, v, suffix)
	}
}

func (p *projector) nonNilValue(dst, src string, v *projection.Value, suffix string) {
	switch v.Kind {
	case projection.Scalar:
		if len(v.Steps) != 0 {
			p.transform(dst, src, v.Steps, suffix)
			return
		}
		expr := src
		if !types.Identical(v.Input, v.Output) {
			expr = p.valueType(v) + "(" + src + ")"
		}
		p.line("%s = %s", dst, expr)
	case projection.Redacted:
		p.line("%s = %s", dst, p.redactionLiteral)
	case projection.Complex:
		p.line("%s.Real, %s.Imag = real(%s), imag(%s)", dst, dst, src, src)
	case projection.Struct:
		p.line("%s = %s(&%s)", dst, p.project[v.View], src)
	case projection.Pointer:
		p.line("%s = new(%s)", dst, p.valueType(v.Elem))
		if v.Elem.Kind == projection.Struct {
			p.line("*%s = %s(%s)", dst, p.project[v.Elem.View], src)
		} else {
			p.value("(*"+dst+")", "(*"+src+")", v.Elem, suffix)
		}
	case projection.Slice, projection.Array:
		if v.Kind == projection.Slice {
			p.line("%s = make(%s,len(%s))", dst, p.valueType(v), src)
		}
		if v.Elem.Kind == projection.Scalar && len(v.Elem.Steps) == 0 && types.Identical(v.Elem.Input, v.Elem.Output) {
			p.line("copy(%s[:], %s[:])", dst, src)
		} else {
			i := p.fresh("i")
			p.line("for %s := range %s {", i, src)
			p.value(dst+"["+i+"]", src+"["+i+"]", v.Elem, suffix+"Item")
			p.line("}")
		}
	case projection.MapObject, projection.MapEntries, projection.MapKeys, projection.MapValues:
		p.mapValue(dst, src, v, suffix)
	case projection.Dynamic:
		p.dynamic(dst, src, v)
	default:
		panic("generator: unknown value kind")
	}
}

// Avoid even binding a map side if it is skipped or replaced by a constant.
func (p *projector) binding(prefix string, v *projection.Value) string {
	if v == nil || v.Kind == projection.Redacted || p.replacement(v.Steps) != "" {
		return "_"
	}
	return p.fresh(prefix)
}

func (p *projector) mapValue(dst, src string, v *projection.Value, suffix string) {
	typ := p.valueType(v)
	var invalid string
	if v.Kind == projection.MapObject {
		if p.redactMapKeys == "" {
			p.redactMapKeys = p.emitter.fresh("lensRedactMapKeys")
		}
		invalid = p.fresh("invalidKeys")
		p.line("var %s []string", invalid)
		p.line("%s = make(%s,len(%s))", dst, typ, src)
	} else {
		p.line("%s = make(%s,0,len(%s))", dst, typ, src)
	}
	k, item := p.binding("key", v.Key), p.binding("item", v.Elem)
	switch {
	case k == "_" && item == "_":
		p.line("for range %s {", src)
	case item == "_":
		p.line("for %s := range %s {", k, src)
	default:
		p.line("for %s,%s := range %s {", k, item, src)
	}
	side := func(name, input string, shape *projection.Value) string {
		if shape == nil {
			return ""
		}
		local := p.fresh("projected" + name)
		p.line("var %s %s", local, p.valueType(shape))
		p.value(local, input, shape, suffix+name)
		return local
	}
	key, value := side("Key", k, v.Key), side("Value", item, v.Elem)
	switch v.Kind {
	case projection.MapObject:
		p.line("if !%s.ValidString(%s) { %s = append(%s, %s) }", p.use("unicode/utf8"), key, invalid, invalid, key)
		p.line("%s[%s] = %s", dst, key, value)
	case projection.MapEntries:
		p.line("%s = append(%s,%s{Key:%s, Value:%s})", dst, dst, strings.TrimPrefix(typ, "[]"), key, value)
	default:
		p.line("%s = append(%s,%s)", dst, dst, cmp.Or(key, value))
	}
	p.line("}")
	if invalid != "" {
		p.line("if len(%s) != 0 { %s(%s, %s) }", invalid, p.redactMapKeys, dst, invalid)
	}
}

// encoding/json replaces invalid UTF-8 with U+FFFD, which could collapse
// distinct keys. Rename only malformed keys in the detached map, after all
// valid names are known. Sorting keeps the numbering independent of map order.
func (g *emitter) emitRedactMapKeys() {
	g.line("// Number malformed keys in byte order, skipping names already in use.")
	g.line("func %s[V any](values map[string]V, invalid []string) {", g.redactMapKeys)
	g.line("%s.Sort(invalid)", g.use("slices"))
	g.line("next := 1")
	g.line("for _, key := range invalid {")
	g.line("for {")
	g.line("name := %s + \"#\" + %s.Itoa(next)", g.redactionLiteral, g.use("strconv"))
	g.line("next++")
	g.line("if _, exists := values[name]; exists { continue }")
	g.line("values[name] = values[key]")
	g.line("delete(values, key)")
	g.line("break")
	g.line("}")
	g.line("}")
	g.line("}")
}

func (p *projector) dynamic(dst, src string, v *projection.Value) {
	if len(v.Cases) == 0 {
		p.line("if %s != nil {", src)
	} else {
		x := p.fresh("concrete")
		p.line("switch %s := %s.(type) {", x, src)
		p.line("case nil:")
		for _, c := range v.Cases {
			p.line("case %s:", p.goType(c.Type))
			if _, ptr := types.Unalias(c.Type).(*types.Pointer); ptr {
				p.line("if %s != nil {", x)
				p.line("%s = %s(%s)", dst, p.project[c.View], x)
				p.line("}")
			} else {
				p.line("%s = %s(&%s)", dst, p.project[c.View], x)
			}
		}
		p.line("default:")
	}
	p.line("%s = %s", dst, p.redactionLiteral)
	p.line("}")
}
