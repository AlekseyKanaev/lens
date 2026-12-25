package generator

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// wireState deduplicates the serializer helpers emitted for one Go file.
type wireState struct {
	jsonField, logObject, logKey string
	helpers                      map[wireShape]string
}

// wireField describes a leaf after inline embedding. JSON and slog share the
// exact same traversal, presence checks and conversions of non-finite numbers.
type wireField struct {
	key, condition, expr, logExpr string
}

// fieldLine applies the same omission and inline guards to either output.
func (g *emitter) fieldLine(f wireField, format string, args ...any) {
	if f.condition != "" {
		g.line("if %s {", f.condition)
	}
	g.line(format, args...)
	if f.condition != "" {
		g.line("}")
	}
}

func (g *emitter) serialize(v *projection.View) {
	var fields []wireField
	plain := len(v.Fields) != 0 && v.Optional == 0
	var collect func(*projection.View, string, []string)
	collect = func(view *projection.View, base string, inherited []string) {
		for _, f := range view.Fields {
			name := f.Source.Name()
			expr := base + "." + name
			guards := inherited
			if f.OptionalIndex >= 0 {
				guards = append(guards, base+".Has"+name+"()")
			}
			if f.Inline {
				plain = false
				child := f.Value
				for child.Kind == projection.Pointer {
					guards = append(guards, expr+" != nil")
					expr = "(*" + expr + ")"
					child = child.Elem
				}
				if child.View.IsRoot() {
					guards = append(guards, "!"+expr+".IsNil()")
				}
				collect(child.View, expr, guards)
				continue
			}
			if fn := g.wireHelper(f.Value, view.Name+name); fn != "" {
				plain = false
				expr = fn + "(" + expr + ")"
			}
			plain = plain && simpleJSONKey(f.Key)
			logExpr := expr
			if g.plan.Slog && needsLogObject(f.Value, false) {
				logExpr = g.logObject() + "{" + expr + "}"
			}
			fields = append(fields, wireField{f.Key, strings.Join(guards, " && "), expr, logExpr})
		}
	}
	collect(v, "v", nil)
	g.marshalJSON(v, fields, plain)
	if g.plan.Slog {
		g.logValue(v, fields)
	}
}

// Standard text handlers format structs inside collections using Go field
// names and pointer addresses. Their JSON counterparts already honor child
// MarshalJSON methods. Direct child views still use their typed LogValue.
func needsLogObject(v *projection.Value, inCollection bool) bool {
	if v == nil {
		return false
	}
	switch v.Kind {
	case projection.Struct, projection.Dynamic:
		return inCollection
	case projection.Complex, projection.MapEntries:
		return true
	case projection.Pointer:
		return needsLogObject(v.Elem, inCollection)
	default:
		return needsLogObject(v.Key, true) || needsLogObject(v.Elem, true)
	}
}

func (g *emitter) logObject() string {
	if g.wire.logObject == "" {
		name := g.fresh("lensLogObject")
		g.wire.logObject = name
		g.line("// %s keeps nested view policies intact in both standard slog handlers.", name)
		g.line("type %s struct { value any }", name)
		g.line("func (x %s) MarshalJSON() ([]byte, error) { return %s.Marshal(x.value) }", name, g.use("encoding/json"))
		g.line("func (x %s) MarshalText() ([]byte, error) { return x.MarshalJSON() }", name)
		g.line("")
	}
	return g.wire.logObject
}

func (g *emitter) emitJSONField() {
	g.wire.jsonField = g.fresh("lensWriteJSONField")
	g.line("func %s(out *%s.Buffer, enc *%s.Encoder, key string, value any) error {", g.wire.jsonField, g.use("bytes"), g.use("encoding/json"))
	g.line("if out.Len() > 1 { out.WriteByte(',') }")
	g.line("out.WriteString(key)")
	g.line("if err := enc.Encode(value); err != nil { return err }")
	g.line("out.Truncate(out.Len()-1) // Remove Encoder.Encode's trailing newline.")
	g.line("return nil")
	g.line("}")
	g.line("")
}

// A method-free copy of a simple view can use its existing JSON tags.
// Fall back for names encoding/json might ignore, even if Lens accepts them.
func simpleJSONKey(key string) bool {
	if key == "" || key == "-" {
		return false
	}
	for _, r := range key {
		if r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func (g *emitter) marshalJSON(v *projection.View, fields []wireField, plain bool) {
	if !plain && len(fields) > 0 && g.wire.jsonField == "" {
		g.emitJSONField()
	}
	g.line("func (v %s) MarshalJSON() ([]byte, error) {", v.Name)
	if v.IsRoot() {
		g.line(`if v.IsNil() { return []byte("null"), nil }`)
	}
	if plain {
		g.line("type fields %s", v.Name)
		g.line("return %s.Marshal(fields(v))", g.use("encoding/json"))
		g.line("}")
		return
	}
	if len(fields) == 0 {
		g.line(`return []byte("{}"), nil`)
		g.line("}")
		return
	}

	// An encoder writes each projected value into one shared object buffer.
	// Encode keys once at generation time, including punctuation that Go's
	// encoding/json would ignore when reading a struct tag.
	g.line("var out %s.Buffer", g.use("bytes"))
	g.line("enc := %s.NewEncoder(&out)", g.use("encoding/json"))
	g.line("out.WriteByte('{')")
	for _, f := range fields {
		key, _ := json.Marshal(f.key) // marshaling a string cannot fail
		g.fieldLine(f, "if err := %s(&out, enc, %q, %s); err != nil { return nil, err }", g.wire.jsonField, string(key)+":", f.expr)
	}
	g.line("out.WriteByte('}')")
	g.line("return out.Bytes(), nil")
	g.line("}")
}

// Inline fields may contribute multiple keys or none. Only count presence
// bits where each bit represents exactly one attribute. Nil roots have
// already returned, so the reserved bit, when present, is clear.
func (g *emitter) attrCapacity(v *projection.View, total int) string {
	if v.Optional < 16 || slices.ContainsFunc(v.Fields, func(f *projection.Field) bool { return f.Inline }) {
		return strconv.Itoa(total)
	}
	bits := g.use("math/bits")
	g.line("count := %d", total-v.Optional)
	if presenceWords(v) == 1 {
		g.line("count += %s.OnesCount64(v.presence)", bits)
	} else {
		g.line("for _, word := range v.presence { count += %s.OnesCount64(word) }", bits)
	}
	return "count"
}

func (g *emitter) logValue(v *projection.View, fields []wireField) {
	slog := g.use("log/slog")
	g.line("func (v %s) LogValue() %s.Value {", v.Name, slog)
	if v.IsRoot() {
		g.line("if v.IsNil() { return %s.AnyValue(nil) }", slog)
	}
	if len(fields) > 0 {
		capacity := g.attrCapacity(v, len(fields))
		g.line("attrs := make([]%s.Attr, 0, %s)", slog, capacity)
		for _, f := range fields {
			g.fieldLine(f, "attrs = append(attrs, %s.Any(%q, %s))", slog, f.key, f.logExpr)
		}
		g.line("if len(attrs) > 0 { return %s.GroupValue(attrs...) }", slog)
	}
	// The standard handlers otherwise discard empty groups.
	g.line("return %s.AnyValue(struct{}{})", slog)
	g.line("}")
}
